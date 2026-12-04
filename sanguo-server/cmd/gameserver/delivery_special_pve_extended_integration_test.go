package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
)

func TestRealDemonRankSettlementAtShanghaiCutoff(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	first, firstLogin, firstCard := createDeliveryRole(t, base, deliveryFixtureRealm, "rankone")
	second, secondLogin, secondCard := createDeliveryRole(t, base, deliveryFixtureRealm, "ranktwo")
	firstBefore, secondBefore := first.balances(t), second.balances(t)
	t.Logf("ranking fixture recipients created through HTTP in original realm 902: %d and %d", firstCard.Role.RoleID, secondCard.Role.RoleID)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Use an unused logical ranking key so processing due periods cannot reach another role.
	realm := 1_000_000_000 + firstCard.Role.RoleID%1_000_000_000
	var occupied int
	err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM game_servers WHERE server_id=?)
		+(SELECT COUNT(*) FROM pve_demon_periods WHERE server_id=?)`, realm, realm).Scan(&occupied)
	if err != nil || occupied != 0 {
		t.Fatalf("isolated ranking namespace %d is already used: count=%d error=%v", realm, occupied, err)
	}
	assets, ids := openDeliverySpecialAssets(t, db)
	yesterday := clock.DayStart(clock.Now()).AddDate(0, 0, -1)
	at := yesterday.Add(22 * time.Hour)
	dayKey := yesterday.Format("20060102")
	day, err := strconv.Atoi(dayKey)
	if err != nil {
		t.Fatal(err)
	}
	repo := pve.NewDemonMySQLRepo(db, ids)
	demon, err := pve.LoadDemon(filepath.Join("..", "..", "configs"), pve.Dependencies{Assets: assets}, repo)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("delivery fixture: interrupt the first rank notice")
	mailbox := &deliveryDemonRetryMailbox{
		notice: mail.NewService(mail.NewMySQLRepo(db), assets, ids, func() time.Time { return at }),
		role:   firstCard.Role.RoleID,
		fail:   failure,
	}
	demon.WithRankedMailbox(mailbox)
	for i, role := range []model.Role{firstCard.Role, secondCard.Role} {
		role.ServerID = realm
		if err := repo.Score(ctx, role, day, 2000, at.Add(time.Duration(i-2)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("ranking fixture: isolated logical key=%d day=%d two equal-score rows; recipient order determined by arrival time", realm, day)
	key := pve.LedgerKey("demon_boss", fmt.Sprintf("%d:%d", realm, day), "rank")
	at = at.Add(-time.Millisecond)
	if err := demon.SettleDue(ctx, realm, at); err != nil {
		t.Fatal(err)
	}
	verifyDeliveryDemonPeriod(t, ctx, db, realm, day, false, false, 0)
	if !maps.Equal(first.balances(t), firstBefore) || !maps.Equal(second.balances(t), secondBefore) {
		t.Fatal("rank rewards arrived before 22:00 Asia/Shanghai")
	}
	t.Logf("settlement at %s: period still open and no asset changes", at.Format(time.RFC3339Nano))

	at = at.Add(time.Millisecond)
	if err := demon.SettleDue(ctx, realm, at); !errors.Is(err, failure) {
		t.Fatalf("expected controlled rank mail interruption: %v", err)
	}
	verifyDeliveryDemonPeriod(t, ctx, db, realm, day, true, false, 1)
	if !maps.Equal(first.balances(t), firstBefore) {
		t.Fatal("failing to enqueue the rank notice did not roll back the first reward")
	}
	var partial int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND request_id=?`,
		firstCard.Role.OriginServerID, firstCard.Role.RoleID, key).Scan(&partial)
	if err != nil || partial != 0 {
		t.Fatalf("interrupted rank reward leaked ledger rows: count=%d error=%v", partial, err)
	}
	t.Logf("settlement at %s: controlled mailbox failure rolled back rank 1; rank 2 delivered and the sealed period remained pending", at.Format(time.RFC3339Nano))

	at = at.Add(time.Second)
	for i := 0; i < 2; i++ {
		if err := demon.SettleDue(ctx, realm, at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	verifyDeliveryDemonPeriod(t, ctx, db, realm, day, true, true, 2)
	first = reloginTutorialRole(t, first, firstLogin, firstCard)
	second = reloginTutorialRole(t, second, secondLogin, secondCard)
	for i, recipient := range []struct {
		client deliveryRequestClient
		role   model.Role
		before map[string]int64
		grants []inventory.Delta
	}{
		{first, firstCard.Role, firstBefore, []inventory.Delta{{Asset: "weapon_soul", Amount: 5}, {Asset: "wushuang_stone", Amount: 25}, {Asset: "wash_stone", Amount: 30}, {Asset: "gold", Amount: 150}}},
		{second, secondCard.Role, secondBefore, []inventory.Delta{{Asset: "weapon_soul", Amount: 3}, {Asset: "wushuang_stone", Amount: 18}, {Asset: "wash_stone", Amount: 22}, {Asset: "gold", Amount: 100}}},
	} {
		rank := i + 1
		var storedPosition int
		err := db.QueryRowContext(ctx, `SELECT settlement_rank FROM pve_demon_scores
			WHERE server_id=? AND day_key=? AND origin_server_id=? AND role_id=? AND delivered=TRUE`,
			realm, day, recipient.role.OriginServerID, recipient.role.RoleID).Scan(&storedPosition)
		if err != nil || storedPosition != rank {
			t.Fatalf("stored rank=%d want=%d: %v", storedPosition, rank, err)
		}
		verifyDeliverySpecialGrants(t, recipient.before, recipient.client.balances(t), recipient.grants)
		checkDeliverySpecialLedger(t, db, recipient.role, key, recipient.grants)
		var inbox mail.Page
		recipient.client.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
		subject := fmt.Sprintf("魔将讨伐第%d名，奖励已发放", rank)
		var notices int
		for _, letter := range inbox.Letters {
			if letter.Subject == subject && letter.Ranked && letter.Category == mail.CategoryRankReward && len(letter.Grants) == 0 {
				notices++
			}
		}
		if notices != 1 {
			t.Fatalf("role %d has %d valid rank %d notices", recipient.role.RoleID, notices, rank)
		}
		t.Logf("rank %d original HTTP role=%d: exact wallet grants=%+v, each with one ledger entry; one HTTP 200/0 rank notice", rank, recipient.role.RoleID, recipient.grants)
	}
}

type deliveryDemonRetryMailbox struct {
	notice *mail.Service
	role   int64
	fail   error
}

func (m *deliveryDemonRetryMailbox) EnqueueRanked(ctx context.Context, role model.Role, id, subject string, grants []inventory.Delta) error {
	if role.RoleID == m.role && m.fail != nil {
		err := m.fail
		m.fail = nil
		return err
	}
	return m.notice.EnqueueRanked(ctx, role, id, subject, grants)
}

func verifyDeliveryDemonPeriod(t *testing.T, ctx context.Context, db *sql.DB, realm int64, day int, sealed, complete bool, delivered int) {
	t.Helper()
	var gotSealed, gotComplete bool
	var gotDelivered int
	err := db.QueryRowContext(ctx, `SELECT sealed,completed,
		(SELECT COUNT(*) FROM pve_demon_scores WHERE server_id=? AND day_key=? AND delivered=TRUE)
		FROM pve_demon_periods WHERE server_id=? AND day_key=?`,
		realm, day, realm, day).Scan(&gotSealed, &gotComplete, &gotDelivered)
	if err != nil || gotSealed != sealed || gotComplete != complete || gotDelivered != delivered {
		t.Fatalf("rank period sealed=%t completed=%t delivered=%d want=%t/%t/%d: %v", gotSealed, gotComplete, gotDelivered, sealed, complete, delivered, err)
	}
}

func openDeliverySpecialAssets(t *testing.T, db *sql.DB) (*inventory.Service, *snowflake.Generator) {
	t.Helper()
	ids, err := snowflake.New(1017, clock.Now, snowflake.NewMySQLRepo(db, deliveryFixtureRealm).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	items, err := inventory.LoadCatalog(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return inventory.NewService(inventory.NewMySQLRepo(db, ids), items), ids
}

type deliveryBaguaOffer struct {
	ID     string            `json:"offer_id"`
	Price  []inventory.Delta `json:"price"`
	Grants []inventory.Delta `json:"grants"`
}

type deliveryBaguaFullView struct {
	deliveryBaguaView
	Wares    *deliveryBaguaOffer `json:"offer"`
	FreeUsed int                 `json:"weekly_free_revive_used"`
	PaidUsed int                 `json:"weekly_paid_revive_used"`
}

func TestRealBaguaMazeFifteenFloors(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	c, login, card := createDeliveryRole(t, base, deliveryFixtureRealm, "mazerun")
	roster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
	saveDeliveryFormation(t, c, "maze-run-formation", 6, 6401)

	const mode = "bagua_maze"
	status := pve.Command{Mode: mode, Action: "status"}
	var state deliveryBaguaFullView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &state)
	if state.Floor != 1 || state.Power <= 0 || state.FreeUsed != 0 || state.PaidUsed != 0 {
		t.Fatalf("maze run requires fresh progress: %+v", state)
	}
	power := state.Power
	paidEarly := pve.Command{Mode: mode, Action: "revive", Key: "paid", Stage: 1, RequestID: "mazerun-paid-too-early"}
	c.post("pve.command", paidEarly).decode(t, http.StatusConflict, 43002, nil)
	t.Log("maze paid revival before using the free revival: HTTP 409/43002")

	assets, _ := openDeliverySpecialAssets(t, db)
	var bossWins []int
	var finalCommand pve.Command
	var finalReply pve.Result
	bought := false
	for cycles := 0; state.Floor <= 15 && cycles < 25; cycles++ {
		floor := state.Floor
		if floor >= 10 && state.FreeUsed == 0 && len(state.Health) > 0 {
			state = useDeliveryBaguaRevive(t, c, db, card.Role, state, "free")
		}
		if floor >= 15 && state.PaidUsed == 0 && len(state.Health) > 0 {
			state = useDeliveryBaguaRevive(t, c, db, card.Role, state, "paid")
		}
		choice := deliveryBaguaRunChoice(t, state, bought)
		cmd := pve.Command{Mode: mode, Action: "challenge", Stage: floor, Choice: choice.Index,
			RequestID: fmt.Sprintf("mazerun-floor-%d-cycle-%d", floor, cycles)}
		if choice.ID == "merchant" || choice.ID == "fountain" {
			cmd.Action = "choose"
		}
		before := c.balances(t)
		reply := readDeliverySpecialPVE(t, c, cmd)
		verifyDeliverySpecialRetry(t, c, cmd, reply)
		var next deliveryBaguaFullView
		decodeTutorialData(t, reply, &next)
		if reply.Replay != nil && reply.Replay.WinnerSide != 0 {
			t.Logf("maze floor %d %s loss HTTP 200/0: reason=%s ticks=%d HP=%+v", floor, choice.ID, reply.Replay.ResultReason, reply.Replay.TotalTicks, next.Health)
			if next.Floor != floor || state.FreeUsed > 0 && state.PaidUsed > 0 {
				t.Fatalf("maze run could not progress through floor %d with available revivals", floor)
			}
			revive := "free"
			if state.FreeUsed > 0 {
				revive = "paid"
			}
			state = useDeliveryBaguaRevive(t, c, db, card.Role, next, revive)
			continue
		}
		ledgerLabel := "floor"
		var cost []inventory.Delta
		if choice.ID == "merchant" {
			cmd, reply, before, cost = buyDeliveryBaguaOffer(t, c, assets, card.Role, next, cmd)
			next = deliveryBaguaFullView{}
			decodeTutorialData(t, reply, &next)
			bought = true
			ledgerLabel = "merchant"
		} else if choice.ID == "fountain" {
			if reply.Replay != nil || !maps.Equal(next.Health, deliveryFountainHealth(state.Health)) {
				t.Fatalf("maze fountain floor %d did not apply the configured health recovery", floor)
			}
		} else {
			if reply.Replay == nil || reply.Presentation == nil || reply.Presentation.SceneType != mode {
				t.Fatalf("maze floor %d %s lacks a winning battle receipt", floor, choice.ID)
			}
			if choice.ID == "boss" {
				bossWins = append(bossWins, floor)
				t.Logf("maze floor %d boss %s: HTTP 200/0 successful battle (%d ticks)", floor, choice.Name, reply.Replay.TotalTicks)
			}
		}
		if next.Floor != floor+1 || next.Power != power || next.Selected != 0 || len(reply.Rewards) == 0 {
			t.Fatalf("maze floor %d %s did not settle with forward progress: %+v", floor, choice.ID, next)
		}
		transfers := append(slices.Clone(cost), reply.Rewards...)
		verifyDeliverySpecialGrants(t, before, c.balances(t), transfers)
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(mode, cmd.RequestID, ledgerLabel), transfers)
		t.Logf("maze floor %d %s HTTP 200/0 with identical retry: advanced to %d, granted=%+v", floor, choice.ID, next.Floor, reply.Rewards)
		finalCommand, finalReply = cmd, reply
		state = next
		if len(state.Pending) > 0 {
			relic := pve.Command{Mode: mode, Action: "relic", Stage: state.Floor, Choice: 1, RequestID: cmd.RequestID + "-relic"}
			if i := slices.Index(state.Pending, "maze_heal"); i >= 0 {
				relic.Choice = i + 1
			}
			chosen := readDeliverySpecialPVE(t, c, relic)
			verifyDeliverySpecialRetry(t, c, relic, chosen)
			state = deliveryBaguaFullView{}
			decodeTutorialData(t, chosen, &state)
		}
	}
	if state.Floor != 16 || len(state.Choices) != 0 || !slices.Equal(bossWins, []int{5, 10, 15}) ||
		!bought || state.FreeUsed != 1 || state.PaidUsed != 1 {
		t.Fatalf("maze completion was incomplete: floor=%d bosses=%v bought=%t free=%d paid=%d",
			state.Floor, bossWins, bought, state.FreeUsed, state.PaidUsed)
	}
	closed := pve.Command{Mode: mode, Action: "challenge", Stage: 16, RequestID: "mazerun-after-complete"}
	c.post("pve.command", closed).decode(t, http.StatusConflict, 43002, nil)
	c = reloginTutorialRole(t, c, login, card)
	var restored deliveryBaguaFullView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &restored)
	if !reflect.DeepEqual(state, restored) {
		t.Fatalf("maze completion changed after relogin: before=%+v after=%+v", state, restored)
	}
	verifyDeliverySpecialReceipt(t, c, finalCommand, finalReply)
	t.Logf("maze full run for role=%d: 15 floors cleared, bosses=%v, purchase and two revivals, completion rejected another encounter and survived relogin",
		card.Role.RoleID, bossWins)
}

func deliveryBaguaRunChoice(t *testing.T, state deliveryBaguaFullView, bought bool) deliveryBaguaChoice {
	t.Helper()
	if state.Floor%5 == 0 {
		if len(state.Choices) != 1 || state.Choices[0].ID != "boss" || state.Choices[0].Index != 1 || state.Choices[0].Power <= 0 {
			t.Fatalf("maze floor %d must expose one named boss choice: %+v", state.Floor, state.Choices)
		}
		return state.Choices[0]
	}
	if state.Selected != 0 {
		if state.Selected < 1 || state.Selected > len(state.Choices) {
			t.Fatalf("maze floor %d selected index %d is outside the offered choices: %+v", state.Floor, state.Selected, state.Choices)
		}
		return state.Choices[state.Selected-1]
	}
	if !bought {
		for _, choice := range state.Choices {
			if choice.ID == "merchant" {
				return choice
			}
		}
	}
	if state.Floor >= 6 {
		for _, choice := range state.Choices {
			if choice.ID == "fountain" {
				return choice
			}
		}
	}
	return chooseDeliveryBaguaNode(t, state.deliveryBaguaView, false)
}

func buyDeliveryBaguaOffer(t *testing.T, c deliveryRequestClient, assets *inventory.Service, role model.Role,
	state deliveryBaguaFullView, choose pve.Command) (pve.Command, pve.Result, map[string]int64, []inventory.Delta) {
	t.Helper()
	if state.Floor != choose.Stage || state.Selected != choose.Choice || state.Wares == nil || state.Wares.ID == "" ||
		len(state.Wares.Price) == 0 || len(state.Wares.Grants) == 0 {
		t.Fatalf("maze merchant failed to supply a live offer: %+v", state)
	}
	before := c.balances(t)
	var funds, spend []inventory.Delta
	for _, price := range state.Wares.Price {
		spend = append(spend, inventory.Delta{Asset: price.Asset, Amount: -price.Amount})
		if have := before[price.Asset]; have < price.Amount {
			funds = append(funds, inventory.Delta{Asset: price.Asset, Amount: price.Amount - have})
		}
	}
	buy := pve.Command{Mode: choose.Mode, Action: "buy", Stage: choose.Stage, Key: state.Wares.ID, RequestID: choose.RequestID + "-buy"}
	wrong := buy
	wrong.Key = "wrong-offer"
	c.post("pve.command", wrong).decode(t, http.StatusBadRequest, 43001, nil)
	if len(funds) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := assets.ApplyWithReason(ctx, role, "delivery:"+buy.RequestID, "delivery.fixture", funds); err != nil {
			t.Fatal(err)
		}
		t.Logf("merchant fixture funds for the new role only: %+v", funds)
		before = c.balances(t)
	}
	result := readDeliverySpecialPVE(t, c, buy)
	verifyDeliverySpecialRetry(t, c, buy, result)
	if result.Replay != nil {
		t.Fatal("merchant offer purchase returned a battle replay")
	}
	for _, gift := range state.Wares.Grants {
		if !slices.Contains(result.Rewards, gift) {
			t.Fatalf("offer %s did not grant %+v", state.Wares.ID, gift)
		}
	}
	t.Logf("maze merchant %s HTTP 200/0: price=%+v offer items=%+v, wrong offer HTTP 400/43001", state.Wares.ID, state.Wares.Price, state.Wares.Grants)
	return buy, result, before, spend
}

func useDeliveryBaguaRevive(t *testing.T, c deliveryRequestClient, db *sql.DB, role model.Role, state deliveryBaguaFullView, method string) deliveryBaguaFullView {
	t.Helper()
	if len(state.Health) == 0 {
		t.Fatal("revival must clear existing health state")
	}
	before := c.balances(t)
	cmd := pve.Command{Mode: "bagua_maze", Action: "revive", Stage: state.Floor, Key: method, RequestID: "mazerun-" + method + "-revive"}
	result := readDeliverySpecialPVE(t, c, cmd)
	verifyDeliverySpecialRetry(t, c, cmd, result)
	var next deliveryBaguaFullView
	decodeTutorialData(t, result, &next)
	free, paid, cost := state.FreeUsed, state.PaidUsed, int64(0)
	if method == "free" {
		free++
	} else {
		paid++
		cost = 100
	}
	if next.Floor != state.Floor || next.Selected != state.Selected || len(next.Health) != 0 ||
		next.FreeUsed != free || next.PaidUsed != paid || result.Replay != nil {
		t.Fatalf("maze %s revival failed to clear health and consume one use: before=%+v after=%+v", method, state, next)
	}
	if cost > 0 {
		moves := []inventory.Delta{{Asset: "gold", Amount: -cost}}
		verifyDeliverySpecialGrants(t, before, c.balances(t), moves)
		checkDeliverySpecialLedger(t, db, role, pve.LedgerKey(cmd.Mode, cmd.RequestID, "revive"), moves)
	} else if !maps.Equal(before, c.balances(t)) {
		t.Fatal("free revival changed the wallet")
	}
	duplicate := cmd
	duplicate.RequestID += "-over-limit"
	c.post("pve.command", duplicate).decode(t, http.StatusConflict, 43002, nil)
	t.Logf("maze %s revival floor %d HTTP 200/0: health slots cleared=%d gold=%d, identical replay, new request rejected HTTP 409/43002",
		method, state.Floor, len(state.Health), cost)
	return next
}
