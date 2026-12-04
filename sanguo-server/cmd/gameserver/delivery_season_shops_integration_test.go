package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/sheji"
)

type deliverySeasonShopOffer struct {
	ID        string            `json:"offer_id"`
	Price     []inventory.Delta `json:"price"`
	Grants    []inventory.Delta `json:"grants"`
	Period    string            `json:"period"`
	Limit     int64             `json:"limit"`
	Remaining int64             `json:"remaining"`
	Available bool              `json:"available"`
}

type deliverySeasonShopReceipt struct {
	Remaining int64             `json:"remaining"`
	Grants    []inventory.Delta `json:"grants"`
}

func TestRealShejiWeeklyRankShop(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	realm := int64(deliveryFixtureRealm)
	const name = "交付测试·社稷周榜"
	opened := clock.DayStart(clock.Now()).AddDate(0, 0, -45)
	var existing string
	err := db.QueryRowContext(ctx, "SELECT server_name FROM game_servers WHERE server_id=?", realm).Scan(&existing)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := db.ExecContext(ctx, "INSERT INTO game_servers(server_id,server_name,status,opened_at) VALUES(?,?,1,?)",
			realm, name, opened.UTC()); err != nil {
			t.Fatal(err)
		}
	case err != nil || existing != name:
		t.Fatalf("refusing to advance an unrelated realm %d: name=%q error=%v", realm, existing, err)
	}
	var activeWeek string
	err = db.QueryRowContext(ctx, "SELECT week_key FROM sheji_seasons WHERE server_id=?", realm).Scan(&activeWeek)
	at := &deliverySeasonClock{}
	monday := clock.WeekStart(clock.Now()).AddDate(0, 0, 7)
	if err == nil {
		active, err := time.ParseInLocation("20060102", activeWeek, clock.Location())
		if err != nil {
			t.Fatal(err)
		}
		if !active.Before(monday) {
			monday = active.AddDate(0, 0, 7)
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	at.set(monday.Add(time.Hour))
	var held int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sheji_cities WHERE server_id=? AND owner_player_id IS NOT NULL", realm).Scan(&held); err != nil || held != 0 {
		t.Fatalf("refusing to advance realm %d with %d existing occupations: %v", realm, held, err)
	}
	redisClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16399"})
	t.Cleanup(func() { _ = redisClient.Close() })
	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatalf("isolated Redis is unavailable: %v", err)
	}
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := sheji.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	accounts := account.NewMySQLRepo(db)
	mode := sheji.NewService(rules, sheji.NewMySQLRepo(db, deps.ids), cache.NewRedisLocker(redisClient), deps.teams, deps.accounts,
		accounts, deps.assets, deps.mailbox, deps.catalog.EncounterCatalog, at.now)
	harness := deps.handler(t, sheji.NewHandler(mode))
	var roles [2]deliverySeasonRole
	for i, tier := range []string{"rare", "normal"} {
		c, login, card := createDeliveryRole(t, base, realm, "shexchg")
		roles[i] = deliverySeasonRole{c, login, card}
		seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6101, 6201, 6301, 6401, 6102, 6202})
		saveDeliveryFormation(t, c, "weekly-sheji-formation", 6, 6401)
		copyDeliveryConflictFormation(t, c, formation.Sheji, 6, "weekly-sheji-preset")
		if balance := c.balances(t)[inventory.ShejiCoins]; balance != 0 {
			t.Fatalf("new sheji role started with %d sheji coins", balance)
		}
		actor := roles[i].use(harness)
		var listed, fought sheji.Result
		actor.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &listed)
		index := slices.IndexFunc(listed.Cities, func(row sheji.CityView) bool { return row.Tier == tier && row.Owner == nil })
		if index < 0 {
			t.Fatalf("no free %s city in realm %d", tier, realm)
		}
		city := listed.Cities[index]
		cmd := sheji.Command{Action: "challenge", City: city.ID, Version: &city.Version, RequestID: "weekly-sheji-capture"}
		actor.post("sheji.command", cmd).decode(t, http.StatusOK, 0, &fought)
		if fought.Outcome != "win" || fought.Replay == nil || fought.Replay.WinnerSide != 0 || fought.City == nil ||
			fought.City.Owner == nil || *fought.City.Owner != card.Role {
			t.Fatalf("sheji rank trial role %d did not capture city %d", card.RoleID, city.ID)
		}
		t.Logf("sheji role=%d captured %s city=%d, actual replay ticks=%d, production score/hour=%d",
			card.RoleID, tier, city.ID, fought.Replay.TotalTicks, city.ScorePerHour)
	}
	var previous sheji.Result
	actor := roles[0].use(harness)
	actor.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &previous)
	cutoff := monday.AddDate(0, 0, 7)
	at.set(cutoff)
	for range 2 {
		if err := mode.SettleDue(ctx, realm, cutoff); err != nil {
			t.Fatal(err)
		}
	}
	var prior, current, cleared sheji.Result
	actor.post("sheji.command", sheji.Command{Action: "rank", Week: previous.Week}).decode(t, http.StatusOK, 0, &prior)
	actor.post("sheji.command", sheji.Command{Action: "rank"}).decode(t, http.StatusOK, 0, &current)
	actor.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &cleared)
	if len(prior.Rankings) != len(roles) || prior.Mine == nil || prior.Mine.Rank != 1 || prior.Mine.Role != roles[0].card.Role ||
		prior.Rankings[1].Role != roles[1].card.Role || prior.Rankings[1].Rank != 2 || prior.Mine.Score <= prior.Rankings[1].Score ||
		len(current.Rankings) != 0 || current.Week == previous.Week || len(cleared.Cities) != 100 ||
		slices.ContainsFunc(cleared.Cities, func(row sheji.CityView) bool { return row.Owner != nil }) {
		t.Fatalf("sheji cutoff failed: historical=%+v current=%+v", prior.Rankings, current.Rankings)
	}
	for i, player := range roles {
		wanted := rules.Ranks[i]
		grants := []inventory.Delta{{Asset: inventory.ShejiCoins, Amount: wanted.Coins},
			{Asset: inventory.Gold, Amount: wanted.Gold}, {Asset: "merit_badge", Amount: wanted.Merit}}
		claimDeliveryImperialMail(t, player.route, "社稷百城周榜奖励", mail.CategoryRankReward, grants)
		if coins := player.route.balances(t)[inventory.ShejiCoins]; coins != wanted.Coins {
			t.Fatalf("role %d realized %d coins from rank claim, expected %d", player.card.RoleID, coins, wanted.Coins)
		}
	}
	t.Logf("sheji realm=%d week=%d finalized twice at Shanghai %s; rank 1/2 scores=%d/%d, coin payouts=%d/%d, map restored neutral",
		realm, previous.Week, cutoff.Format(time.RFC3339), prior.Mine.Score, prior.Rankings[1].Score, rules.Ranks[0].Coins, rules.Ranks[1].Coins)
	checkDeliveryRealSeasonShop(t, db, roles[0], "sheji", "sheji_flag_thread", inventory.ShejiCoins, true)
}

func TestRealImperialSealShop(t *testing.T) {
	runDeliveryImperialRankedFinalAndAuction(t, func(db *sql.DB, winner, predicted deliverySeasonRole) {
		seals := predicted.route.balances(t)[inventory.ImperialSeal]
		if seals <= 0 || seals >= 90 {
			t.Fatalf("prediction-only role balance does not match expected small payout: %d", seals)
		}
		cmd := liveops.CommercialCommand{Action: "shop_buy", RequestID: "prediction-insufficient-seals", Key: "imperial_lord_gem", Count: 1}
		before := predicted.route.balances(t)
		predicted.route.post("liveops.commercial", cmd).decode(t, http.StatusConflict, 40993, nil)
		if !maps.Equal(before, predicted.route.balances(t)) {
			t.Fatal("rejected seal purchase changed the prediction recipient's wallet")
		}
		t.Logf("prediction-only payout of %d seals reached wallet; 90-seal purchase refused without debit or reward", seals)
		checkDeliveryRealSeasonShop(t, db, winner, "imperial", "imperial_siege_blueprint", inventory.ImperialSeal, true)
	})
}

func TestRealSandtableMeritShop(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliverySandtableSeason(t, base, db, func(run deliverySandtableRun) {
		checkDeliveryRealSeasonShop(t, db, run.roles[0], "sandtable", "sandtable_antique_shard_choice", inventory.SandtableMerit, false)
	}, nil)
}

func readDeliverySeasonShop(t *testing.T, c deliveryRequestClient, shop, offer string) deliverySeasonShopOffer {
	t.Helper()
	var shelves []struct {
		ID     string                    `json:"shop_id"`
		Offers []deliverySeasonShopOffer `json:"offers"`
	}
	readDeliveryCommercial(t, c, liveops.CommercialCommand{Action: "shop", Key: shop}, &shelves)
	if len(shelves) == 1 && shelves[0].ID == shop {
		i := slices.IndexFunc(shelves[0].Offers, func(row deliverySeasonShopOffer) bool { return row.ID == offer })
		if i >= 0 {
			return shelves[0].Offers[i]
		}
	}
	t.Fatalf("shop %s did not expose offer %s", shop, offer)
	return deliverySeasonShopOffer{}
}

func checkDeliveryRealSeasonShop(t *testing.T, db *sql.DB, player deliverySeasonRole, shopID, offerID, currency string, requireSellout bool) {
	t.Helper()
	c := player.route
	offer := readDeliverySeasonShop(t, c, shopID, offerID)
	if !offer.Available || offer.Period != "week" || offer.Limit <= 0 || offer.Remaining != offer.Limit ||
		len(offer.Price) != 1 || offer.Price[0].Asset != currency || offer.Price[0].Amount <= 0 || len(offer.Grants) != 1 {
		t.Fatalf("shop %s initial offer differs from price, weekly limit and grants: %+v", shopID, offer)
	}
	before := c.balances(t)
	count := min(offer.Limit, before[currency]/offer.Price[0].Amount)
	if count < 1 || requireSellout && count != offer.Limit {
		t.Fatalf("role %d earned too little %s: %d available for unit price %d and cap %d",
			player.card.RoleID, currency, before[currency], offer.Price[0].Amount, offer.Limit)
	}
	tooMany := liveops.CommercialCommand{Action: "shop_buy", Key: offerID, RequestID: "season-shop-over-limit", Count: offer.Limit + 1}
	c.post("liveops.commercial", tooMany).decode(t, http.StatusConflict, 40991, nil)
	if updated := readDeliverySeasonShop(t, c, shopID, offerID); updated.Remaining != offer.Limit || !maps.Equal(before, c.balances(t)) {
		t.Fatalf("over-limit attempt changed shop or wallet for %s", offerID)
	}
	cmd := liveops.CommercialCommand{Action: "shop_buy", Key: offerID, RequestID: "season-shop-order", Count: count}
	var bought deliverySeasonShopReceipt
	readDeliveryCommercial(t, c, cmd, &bought)
	grant := offer.Grants[0]
	grant.Amount *= count
	cost := offer.Price[0].Amount * count
	if bought.Remaining != offer.Limit-count || !slices.Equal(bought.Grants, []inventory.Delta{grant}) {
		t.Fatalf("shop %s returned incorrect settlement: %+v", shopID, bought)
	}
	c = reloginTutorialRole(t, c, player.login, player.card)
	var retry deliverySeasonShopReceipt
	readDeliveryCommercial(t, c, cmd, &retry)
	altered := cmd
	altered.Count++
	c.post("liveops.commercial", altered).decode(t, http.StatusConflict, 40992, nil)
	remaining := readDeliverySeasonShop(t, c, shopID, offerID)
	overRemaining := cmd
	overRemaining.RequestID, overRemaining.Count = "season-shop-after-order-limit", remaining.Remaining+1
	c.post("liveops.commercial", overRemaining).decode(t, http.StatusConflict, 40991, nil)
	after := c.balances(t)
	if !reflect.DeepEqual(retry, bought) || remaining.Remaining != bought.Remaining || remaining.Available != (bought.Remaining > 0) ||
		after[currency] != before[currency]-cost || after[grant.Asset] != before[grant.Asset]+grant.Amount {
		t.Fatalf("shop %s debit, rewards, quota or original request replay did not restore", shopID)
	}
	role := player.card.Role
	var debit, credit int64
	var lines, receipts int
	err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN reason='commercial.shop' THEN delta END),0),
		COALESCE(SUM(CASE WHEN reason='commercial.shop.reward' THEN delta END),0) FROM currency_ledger
		WHERE server_id=? AND origin_server_id=? AND player_id=? AND reason IN ('commercial.shop','commercial.shop.reward')`,
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&lines, &debit, &credit)
	if err != nil || lines != 2 || debit != -cost || credit != grant.Amount {
		t.Fatalf("shop %s stored unexpected ledger lines=%d debit=%d credit=%d: %v", shopID, lines, debit, credit, err)
	}
	err = db.QueryRow(`SELECT COUNT(*) FROM commercial_commands WHERE server_id=? AND origin_server_id=? AND role_id=?`,
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&receipts)
	if err != nil || receipts != 1 {
		t.Fatalf("shop %s stored %d purchase receipts, expected one: %v", shopID, receipts, err)
	}
	week := fmt.Sprintf("week:%s", clock.WeekStart(clock.Now()).Format("20060102"))
	var storedCount int64
	err = db.QueryRow(`SELECT amount FROM commercial_buckets WHERE server_id=? AND origin_server_id=? AND role_id=?
		AND period_key=? AND bucket_key=?`, role.ServerID, role.OriginServerID, role.RoleID, week, "offer:"+offerID).Scan(&storedCount)
	if err != nil || storedCount != count {
		t.Fatalf("shop %s stored quota %d, expected %d: %v", shopID, storedCount, count, err)
	}
	t.Logf("native shop=%s offer=%s role=%d %s balance=%d→%d, %s +%d, bought %d/%d; MySQL debit/credit and one receipt, limit and altered replay rejected, exact replay preserved after login",
		shopID, offerID, role.RoleID, currency, before[currency], after[currency], grant.Asset, grant.Amount, count, offer.Limit)
}
