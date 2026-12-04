package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const playerSystemsSchema = "sanguo_delivery_batch1_test"

type deliveryPlayerSystems struct {
	db     *sql.DB
	role   model.Role
	assets *inventory.Service
	ids    *snowflake.Generator
}

func TestRealPlayerMailInventoryAndTasks(t *testing.T) {
	upstream := deliveryTarget(t)
	if upstream.String() != "http://127.0.0.1:18080" {
		t.Fatal("player systems tests require http://127.0.0.1:18080")
	}
	db := openPlayerSystemsFixtureDB(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	base.do(http.MethodGet, "/readyz", nil).decode(t, http.StatusOK, 0, nil)
	c, login, created := createDeliveryRole(t, base, 1001, "b2sys")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	f := newDeliveryPlayerSystems(t, ctx, db, created.Role, created.Nickname)
	t.Logf("player systems: isolated schema %s, new role %d on %d", playerSystemsSchema, f.role.RoleID, f.role.OriginServerID)

	f.checkMail(t, ctx, c)
	day := f.checkDailyTasks(t, ctx, c)
	f.checkInventory(t, ctx, c)
	mailBefore := readPlayerMail(t, c, "")
	var bagBefore, bagAfter inventory.Bag
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bagBefore)
	c = reloginTutorialRole(t, c, login, created)
	status := readPlayerTasks(t, c)
	requirePlayerTask(t, status.DailyChests, "20", true, true)
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bagAfter)
	if status.BusinessDay != day || !reflect.DeepEqual(bagBefore, bagAfter) ||
		!reflect.DeepEqual(mailBefore, readPlayerMail(t, c, "")) {
		t.Fatal("re-login did not restore the same business day, claimed daily chest, mailbox and inventory")
	}
	t.Logf("re-login preserved business-day %d claims, mail and inventory", day)
}

func newDeliveryPlayerSystems(t *testing.T, ctx context.Context, db *sql.DB, role model.Role, wantName string) deliveryPlayerSystems {
	t.Helper()
	var nickname string
	err := db.QueryRowContext(ctx, "SELECT nickname FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?",
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&nickname)
	if err != nil || nickname != wantName {
		t.Fatalf("new role was not found in the dedicated schema: role=%d error=%v", role.RoleID, err)
	}
	catalog, err := inventory.LoadCatalog(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	ids, err := snowflake.New(1020, clock.Now, snowflake.NewMySQLRepo(db, role.ServerID).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	return deliveryPlayerSystems{db: db, role: role, ids: ids,
		assets: inventory.NewService(inventory.NewMySQLRepo(db, ids), catalog)}
}

func openPlayerSystemsFixtureDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SANGUO_TEST_DELIVERY_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set SANGUO_TEST_DELIVERY_MYSQL_DSN for the isolated player systems fixture database")
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil || parsed.DBName != playerSystemsSchema || parsed.Net != "tcp" || parsed.Addr != "127.0.0.1:3306" {
		t.Fatal("player systems fixtures require the dedicated local MySQL database")
	}
	settings := &config.Config{MySQLDSN: dsn}
	if err := configureGameDatabase(settings); err != nil {
		t.Fatal("invalid fixture connection configuration")
	}
	db, err := sql.Open("mysql", settings.MySQLDSN)
	if err != nil {
		t.Fatal("failed to open the fixture database")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var schema string
	if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&schema); err != nil || schema != playerSystemsSchema {
		t.Fatalf("fixture schema=%q: %v", schema, err)
	}
	return db
}

func (f deliveryPlayerSystems) checkMail(t *testing.T, ctx context.Context, c deliveryRequestClient) {
	t.Helper()
	repo := mail.NewMySQLRepo(f.db)
	mailbox := mail.NewService(repo, f.assets, f.ids, clock.Now)
	for i := range 41 {
		key := fmt.Sprintf("player-systems-notice-%02d", i)
		if err := mailbox.Enqueue(ctx, f.role, key, key, nil); err != nil {
			t.Fatal(err)
		}
	}
	ordinary := []inventory.Delta{{Asset: inventory.DragonJade, Amount: 7}, {Asset: "gem_choice_1", Amount: 1}}
	for range 2 {
		if err := mailbox.Enqueue(ctx, f.role, "player-systems-mail", "普通奖励夹具", ordinary); err != nil {
			t.Fatal(err)
		}
	}
	ranked := []inventory.Delta{{Asset: inventory.Gold, Amount: 15}}
	if err := mailbox.EnqueueRanked(ctx, f.role, "player-systems-rank", "排行奖励夹具", ranked); err != nil {
		t.Fatal(err)
	}
	history := mail.NewService(repo, f.assets, f.ids, func() time.Time { return clock.Now().AddDate(0, 0, -31) })
	if err := history.Enqueue(ctx, f.role, "player-systems-old-mail", "历史普通通知夹具", nil); err != nil {
		t.Fatal(err)
	}
	f.unsetLegacyMailPolicy(t, ctx, "player-systems-old-mail")
	if err := history.Enqueue(ctx, f.role, "player-systems-expired-mail", "已过期普通通知夹具", nil); err != nil {
		t.Fatal(err)
	}

	before := readPlayerRedPoints(t, c)
	if playerPoint(before, "mail_unread") < 42 || playerPoint(before, "rank_mail") != 1 {
		t.Fatalf("generated mail did not create the expected unread badges: %v", before)
	}
	first := readPlayerMail(t, c, "")
	if len(first.Letters) != 40 || first.Next != strconv.FormatInt(first.Letters[39].ID, 10) {
		t.Fatalf("mail first page=%d next=%q", len(first.Letters), first.Next)
	}
	second := readPlayerMail(t, c, first.Next)
	if len(second.Letters) < 3 || second.Next != "" {
		t.Fatalf("mail second page=%d next=%q", len(second.Letters), second.Next)
	}
	letters := append(first.Letters, second.Letters...)
	for i := 1; i < len(letters); i++ {
		if letters[i-1].ID <= letters[i].ID {
			t.Fatal("mail pages were not strictly ordered and disjoint")
		}
	}
	normal := findPlayerLetter(t, letters, "普通奖励夹具")
	rank := findPlayerLetter(t, letters, "排行奖励夹具")
	historical := findPlayerLetter(t, letters, "历史普通通知夹具")
	if !rank.Ranked || normal.Ranked || normal.Category != mail.CategorySystem || rank.Category != mail.CategoryRankReward ||
		normal.ExpiresAt == nil || normal.ExpiresAt.Sub(normal.CreatedAt) != 30*24*time.Hour ||
		historical.Category != "" || historical.ExpiresAt != nil || time.Since(historical.CreatedAt) < 30*24*time.Hour {
		t.Fatal("fixture did not distinguish ranked, normal and historical mail")
	}
	if slices.ContainsFunc(letters, func(letter mail.Letter) bool { return letter.Subject == "已过期普通通知夹具" }) {
		t.Fatal("the live mailbox includes a classified message past its deadline")
	}
	balance := c.balances(t)
	for _, letter := range []mail.Letter{normal, rank, historical} {
		input := struct {
			ID int64 `json:"mail_id,string"`
		}{letter.ID}
		var claimed, replay mail.Letter
		c.post("mail.claim", input).decode(t, http.StatusOK, 0, &claimed)
		c.post("mail.claim", input).decode(t, http.StatusOK, 0, &replay)
		if claimed.ID != letter.ID || claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, replay) {
			t.Fatalf("mail %d claim or replay failed", letter.ID)
		}
		f.requireLedger(t, ctx, "mail:"+strconv.FormatInt(letter.ID, 10), len(letter.Grants))
	}
	after := c.balances(t)
	if after[inventory.DragonJade]-balance[inventory.DragonJade] != 7 || after[inventory.Gold]-balance[inventory.Gold] != 15 {
		t.Fatal("mail rewards did not credit exactly once")
	}
	points := readPlayerRedPoints(t, c)
	if points.Version <= before.Version || playerPoint(points, "mail_unread") != playerPoint(before, "mail_unread")-2 ||
		playerPoint(points, "rank_mail") != 0 {
		t.Fatalf("ordinary/ranked mail claims did not clear the corresponding indicators: %v", points)
	}
	t.Logf("mail: pages %d/%d, ordinary and ranked grants once, mail_unread %d→%d, rank_mail 1→0; 31-day ordinary notification still lists and claims",
		len(first.Letters), len(second.Letters), playerPoint(before, "mail_unread"), playerPoint(points, "mail_unread"))
}

func readPlayerMail(t *testing.T, c deliveryRequestClient, before string) mail.Page {
	t.Helper()
	var page mail.Page
	c.post("mail.list", struct {
		Before string `json:"before,omitempty"`
	}{before}).decode(t, http.StatusOK, 0, &page)
	return page
}

func findPlayerLetter(t *testing.T, letters []mail.Letter, subject string) mail.Letter {
	t.Helper()
	index := slices.IndexFunc(letters, func(l mail.Letter) bool { return l.Subject == subject })
	if index < 0 {
		t.Fatalf("missing mail fixture %q", subject)
	}
	return letters[index]
}

func (f deliveryPlayerSystems) checkDailyTasks(t *testing.T, ctx context.Context, c deliveryRequestClient) int {
	t.Helper()
	initial := readPlayerTasks(t, c)
	claim := liveops.TaskClaim{RequestID: "player-systems-daily-20", Scope: liveops.TaskDailyChest, Key: "20", Day: initial.BusinessDay}
	c.post("liveops.tasks.claim", claim).decode(t, http.StatusConflict, 48003, nil)
	c.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "player-systems-trial"}).
		decode(t, http.StatusOK, 0, nil)
	c.post("recruit.draw", recruit.DrawRequest{RequestID: "player-systems-tutorial-draw", HallID: recruit.NormalHall,
		TutorialTrigger: recruit.FirstSingle, PaymentMethod: recruit.PayFree, DrawCount: 1}).decode(t, http.StatusOK, 0, nil)
	saveTutorialFormation(t, c, "player-systems-formation", 1)
	clearTutorialCampaignStage(t, c, 1, "")
	sweep := pve.Command{Mode: "campaign", Action: "sweep", Stage: 1, Count: 4, RequestID: "player-systems-sweep"}
	c.post("pve.command", sweep).decode(t, http.StatusOK, 0, nil)
	ready := readPlayerTasks(t, c)
	c.post("pve.command", sweep).decode(t, http.StatusOK, 0, nil)
	replayed := readPlayerTasks(t, c)
	if ready.BusinessDay != initial.BusinessDay || ready.DailyPoints < 20 || replayed.DailyPoints != ready.DailyPoints ||
		playerPoint(initial.RedPoints, "daily_chests") != 0 || playerPoint(ready.RedPoints, "daily_chests") < 1 {
		t.Fatalf("campaign/recruit actions did not produce one set of daily progress: before=%d after=%d replay=%d", initial.DailyPoints, ready.DailyPoints, replayed.DailyPoints)
	}
	requirePlayerTask(t, ready.DailyTasks, "daily_main_or_sweeps", true, false)
	requirePlayerTask(t, ready.DailyTasks, "daily_normal_draws", true, false)
	requirePlayerTask(t, ready.DailyChests, "20", true, false)
	stale := claim
	yesterday := clock.DayStart(clock.Now()).AddDate(0, 0, -1)
	stale.Day = yesterday.Year()*10000 + int(yesterday.Month())*100 + yesterday.Day()
	stale.RequestID = "player-systems-stale-day"
	c.post("liveops.tasks.claim", stale).decode(t, http.StatusConflict, 48003, nil)

	before := c.balances(t)
	var paid, repeat, already liveops.TaskClaimResult
	c.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &paid)
	c.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &repeat)
	claim.RequestID += "-same-chest"
	c.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &already)
	after := c.balances(t)
	if paid.Already || !reflect.DeepEqual(paid, repeat) || !already.Already || len(already.Grants) != 0 ||
		after[inventory.Gold]-before[inventory.Gold] != 50 || after["copper_chest"]-before["copper_chest"] != 2 ||
		after["normal_recruit_token"]-before["normal_recruit_token"] != 2 {
		t.Fatal("daily chest failed same-request replay, new-request deduplication or asset posting")
	}
	f.requireLedgerReason(t, ctx, "liveops.tasks.daily_chest", 3)
	settled := readPlayerTasks(t, c)
	requirePlayerTask(t, settled.DailyChests, "20", true, true)
	if settled.RedPoints.Version <= ready.RedPoints.Version ||
		playerPoint(settled.RedPoints, "daily_chests") != playerPoint(ready.RedPoints, "daily_chests")-1 {
		t.Fatal("daily chest badge did not decrease after its grant")
	}
	t.Logf("daily tasks: %d→%d points from real actions, stale date rejected, chest badge %d→%d; three grants posted once",
		initial.DailyPoints, ready.DailyPoints, playerPoint(ready.RedPoints, "daily_chests"), playerPoint(settled.RedPoints, "daily_chests"))
	return ready.BusinessDay
}

func readPlayerTasks(t *testing.T, c deliveryRequestClient) liveops.TasksStatus {
	t.Helper()
	var status liveops.TasksStatus
	c.post("liveops.tasks.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	return status
}

func readPlayerRedPoints(t *testing.T, c deliveryRequestClient) liveops.RedPointStatus {
	t.Helper()
	var status liveops.RedPointStatus
	c.post("liveops.redpoints.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	return status
}

func playerPoint(status liveops.RedPointStatus, name string) int {
	for _, group := range status.Groups {
		for _, child := range group.Children {
			if child.Key == name {
				return child.Count
			}
		}
	}
	return -1
}

func requirePlayerTask(t *testing.T, tasks []liveops.TaskView, id string, complete, claimed bool) {
	t.Helper()
	index := slices.IndexFunc(tasks, func(entry liveops.TaskView) bool { return entry.ID == id })
	if index < 0 || tasks[index].Complete != complete || tasks[index].Claimed != claimed {
		t.Fatalf("task %s missing or has wrong completion/claim state", id)
	}
}

func (f deliveryPlayerSystems) checkInventory(t *testing.T, ctx context.Context, c deliveryRequestClient) {
	t.Helper()
	before := c.balances(t)
	open := struct {
		RequestID string `json:"request_id"`
		inventory.OpenRequest
	}{"player-systems-open", inventory.OpenRequest{Asset: "copper_chest", Quantity: 1}}
	for range 2 {
		c.post("inventory.open", open).decode(t, http.StatusOK, 0, nil)
	}
	open.Quantity = 2
	c.post("inventory.open", open).decode(t, http.StatusConflict, 40943, nil)
	open.RequestID = "player-systems-select"
	open.OpenRequest = inventory.OpenRequest{Asset: "gem_choice_1", Quantity: 1, Choice: "gem_ruby_2"}
	c.post("inventory.open", open).decode(t, http.StatusBadRequest, 40041, nil)
	open.Choice = "gem_ruby_1"
	c.post("inventory.open", open).decode(t, http.StatusOK, 0, nil)

	exchange := struct {
		RequestID string `json:"request_id"`
		inventory.ExchangeRequest
	}{"player-systems-exchange", inventory.ExchangeRequest{From: inventory.DragonJade, To: inventory.Gold, Units: 2}}
	for range 2 {
		c.post("inventory.exchange", exchange).decode(t, http.StatusOK, 0, nil)
	}
	after := c.balances(t)
	if after[inventory.Copper]-before[inventory.Copper] != 50000 || after["copper_chest"] != before["copper_chest"]-1 ||
		after["gem_choice_1"] != before["gem_choice_1"]-1 || after["gem_ruby_1"] != before["gem_ruby_1"]+1 ||
		after[inventory.DragonJade] != before[inventory.DragonJade]-2 || after[inventory.Gold] != before[inventory.Gold]+2 {
		t.Fatal("opening or exchanging logged an unexpected asset change")
	}
	for _, id := range []string{"player-systems-open", "player-systems-select", "player-systems-exchange"} {
		f.requireLedger(t, ctx, "inventory.client:"+id, 2)
	}
	t.Log("inventory: daily chest awarded 50,000 copper, selector rejected an invalid gem and granted the valid gem, 2 dragon jade exchanged for 2 gold exactly once")
	f.checkOverflow(t, ctx, c, after["normal_recruit_token"])
}

func (f deliveryPlayerSystems) checkOverflow(t *testing.T, ctx context.Context, c deliveryRequestClient, starting int64) {
	t.Helper()
	const stackLimit = 999_999_999_999_999
	const asset = "normal_recruit_token"
	beforeSeed := clock.Now().UTC()
	if err := f.assets.ApplyWithReason(ctx, f.role, "player-systems-overflow-seed", "delivery.fixture",
		[]inventory.Delta{{Asset: asset, Amount: stackLimit - starting + 3}}); err != nil {
		t.Fatal(err)
	}
	parcel := onlyPlayerParcel(t, c, asset, 3)
	expiry := parcel.ExpiresAt.Sub(beforeSeed)
	if expiry < 30*24*time.Hour-time.Second || expiry > 30*24*time.Hour+5*time.Second {
		t.Fatalf("overflow lifetime=%s, want 30 days", expiry)
	}
	claim := struct {
		RequestID string `json:"request_id"`
		ParcelID  int64  `json:"parcel_id,string"`
	}{"player-systems-full-claim", parcel.ID}
	c.post("inventory.claim_overflow", claim).decode(t, http.StatusConflict, 40942, nil)
	spend := recruit.DrawRequest{HallID: recruit.NormalHall, DrawCount: 1, PaymentMethod: recruit.PayToken}
	for i := range 3 {
		spend.RequestID = fmt.Sprintf("player-systems-free-capacity-%d", i)
		c.post("recruit.draw", spend).decode(t, http.StatusOK, 0, nil)
		if i != 1 {
			claim.RequestID = fmt.Sprintf("player-systems-overflow-claim-%d", i)
			for range 2 {
				c.post("inventory.claim_overflow", claim).decode(t, http.StatusOK, 0, nil)
			}
			f.requireLedger(t, ctx, "inventory.client:"+claim.RequestID, 2)
		}
		if i == 0 {
			remaining := onlyPlayerParcel(t, c, asset, 2)
			if remaining.ID != parcel.ID {
				t.Fatal("partial claim replaced the original overflow parcel")
			}
		}
	}
	var bag inventory.Bag
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	if len(bag.Overflow) != 0 || c.balances(t)[asset] != stackLimit {
		t.Fatal("a completed overflow claim did not remove its original parcel")
	}

	if err := f.assets.ApplyWithReason(ctx, f.role, "player-systems-expiry-seed", "delivery.fixture",
		[]inventory.Delta{{Asset: asset, Amount: 1}}); err != nil {
		t.Fatal(err)
	}
	expired := onlyPlayerParcel(t, c, asset, 1)
	// 只调整本次新建角色的指定溢出包裹期限。
	update, err := f.db.ExecContext(ctx, `UPDATE inventory_overflow SET expires_at=?
		WHERE server_id=? AND origin_server_id=? AND player_id=? AND id=? AND source_request_id=?`,
		clock.Now().UTC().Add(-time.Minute), f.role.ServerID, f.role.OriginServerID, f.role.RoleID, expired.ID, "player-systems-expiry-seed")
	checkFixtureRows(t, update, err, 1)
	claim.RequestID, claim.ParcelID = "player-systems-expired-claim", expired.ID
	c.post("inventory.claim_overflow", claim).decode(t, http.StatusNotFound, 40441, nil)
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	f.requireLedger(t, ctx, "inventory.client:"+claim.RequestID, 0)
	if len(bag.Overflow) != 0 || c.balances(t)[asset] != stackLimit {
		t.Fatal("the expired overflow parcel remained claimable or changed assets")
	}
	t.Logf("overflow: 30-day lifetime, full stack rejected, actual token spending freed capacity for 1+2 partial/full claims; expired parcel %d hidden and rejected without ledger writes", expired.ID)
}

func onlyPlayerParcel(t *testing.T, c deliveryRequestClient, asset string, amount int64) inventory.Parcel {
	t.Helper()
	var bag inventory.Bag
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	if len(bag.Overflow) != 1 || bag.Overflow[0].Asset != asset || bag.Overflow[0].Amount != amount {
		t.Fatalf("expected one %s overflow parcel of %d: %+v", asset, amount, bag.Overflow)
	}
	return bag.Overflow[0]
}

func (f deliveryPlayerSystems) requireLedger(t *testing.T, ctx context.Context, requestID string, want int) {
	t.Helper()
	var count int
	err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND request_id=?",
		f.role.OriginServerID, f.role.RoleID, requestID).Scan(&count)
	if err != nil || count != want {
		t.Fatalf("ledger %s rows=%d want=%d: %v", requestID, count, want, err)
	}
}

func (f deliveryPlayerSystems) requireLedgerReason(t *testing.T, ctx context.Context, reason string, want int) {
	t.Helper()
	var count int
	err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND reason=?",
		f.role.OriginServerID, f.role.RoleID, reason).Scan(&count)
	if err != nil || count != want {
		t.Fatalf("ledger reason %s rows=%d want=%d: %v", reason, count, want, err)
	}
}
