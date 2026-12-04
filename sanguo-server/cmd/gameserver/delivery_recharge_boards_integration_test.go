package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

const weeklyCashBoard = "weekly_recharge_rank"
const mergedCashBoard = "merge_server_emperor_rank"

type rechargeBoardFixture struct {
	ctx      context.Context
	db       *sql.DB
	base     deliveryRequestClient
	deps     deliverySeasonDependencies
	clock    *deliverySeasonClock
	service  *liveops.Commercial
	harness  *httptest.Server
	payments deliveryRequestClient
}

type checkedRechargeBoard struct {
	Board    string    `json:"board"`
	Period   string    `json:"period"`
	Starts   time.Time `json:"starts_at"`
	Ends     time.Time `json:"ends_at"`
	Ready    time.Time `json:"settles_after"`
	Featured []int     `json:"featured"`
	Leaders  []struct {
		Role  model.Role `json:"role"`
		Score int64      `json:"score"`
		At    int64      `json:"reached_micros"`
		Rank  int        `json:"rank"`
	} `json:"leaders"`
}

func makeRechargeBoardFixture(t *testing.T) rechargeBoardFixture {
	t.Helper()
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_RECHARGE_BOARDS_", "http://127.0.0.1:18102", "sanguo_delivery_recharge_boards_test")
	deps := newDeliverySeasonDependencies(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	t.Cleanup(cancel)
	if _, err := db.ExecContext(ctx, `UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))
		WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	rules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruitRules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	at := &deliverySeasonClock{}
	attestedRoster := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	commercial := liveops.NewCommercial(rules, liveops.NewCommercialRepo(db, deps.ids), deps.accounts, deps.assets, attestedRoster,
		deps.mailbox, []byte(strings.Repeat("b", 32)), at.now)
	harness := deps.handler(t, commercial)
	return rechargeBoardFixture{ctx, db, base, deps, at, commercial, harness, deliveryRequestClient{base: harness.URL, client: base.client}}
}

func (f rechargeBoardFixture) player(t *testing.T, realm int64, prefix string) deliverySeasonRole {
	t.Helper()
	unique := strconv.FormatInt(time.Now().UnixNano(), 36)
	login := deliveryCredentials{Account: prefix + "_" + unique, Password: "Delivery84_" + unique}
	var auth account.PasswordAuthResult
	f.base.post("account.register", login).decode(t, http.StatusOK, 0, &auth)
	if !slices.ContainsFunc(auth.Servers, func(server account.Server) bool {
		return server.ID == realm && (server.Status == account.ServerOpen || server.Status == account.ServerRecommended)
	}) {
		t.Fatalf("the intended fixture realm %d was unavailable in the real account directory", realm)
	}
	var card account.RoleCard
	f.base.post("account.role.create", deliveryCharacter{Credential: auth.Credential, OriginID: realm,
		Nickname: "验" + unique[len(unique)-8:], RequestID: "create"}).decode(t, http.StatusOK, 0, &card)
	client := selectTutorialRole(t, f.base, auth.Credential, card)
	return deliverySeasonRole{client, login, card}
}

func (f rechargeBoardFixture) pay(t *testing.T, role model.Role, label string, paid, posted time.Time, repeat bool) liveops.PaymentNotice {
	t.Helper()
	notice := newDeliveryPaymentNotice(role, label, "jade_648", 64800)
	notice.PaidAt, notice.IssuedAt = paid, posted
	f.clock.set(posted)
	sendDeliveryPaymentNotice(t, f.payments, notice).decode(t, http.StatusOK, 0, nil)
	if repeat {
		sendDeliveryPaymentNotice(t, f.payments, notice).decode(t, http.StatusOK, 0, nil)
	}
	return notice
}

func (f rechargeBoardFixture) paySeries(t *testing.T, role model.Role, prefix string, count int, at time.Time) liveops.PaymentNotice {
	t.Helper()
	var last liveops.PaymentNotice
	for i := range count {
		when := at.Add(time.Duration(i) * time.Second)
		last = f.pay(t, role, prefix+"-"+strconv.Itoa(i+1), when, when, false)
	}
	return last
}

func (f rechargeBoardFixture) refund(t *testing.T, notice liveops.PaymentNotice, at time.Time) {
	t.Helper()
	f.clock.set(at)
	notice.Event, notice.IssuedAt, notice.RefundAt = "refunded", at, &at
	for range 2 {
		sendDeliveryPaymentNotice(t, f.payments, notice).decode(t, http.StatusOK, 0, nil)
	}
}

func (f rechargeBoardFixture) board(t *testing.T, player deliverySeasonRole, key string) checkedRechargeBoard {
	t.Helper()
	var boards []checkedRechargeBoard
	readDeliveryCommercial(t, player.use(f.harness), liveops.CommercialCommand{Action: "ranking", Key: key}, &boards)
	if len(boards) != 1 || boards[0].Period != key {
		t.Fatalf("pay board %q returned %d exact periods", key, len(boards))
	}
	return boards[0]
}

func assertRechargeBoardOrder(t *testing.T, board checkedRechargeBoard, players []deliverySeasonRole, scores []int64) {
	t.Helper()
	if len(board.Leaders) != len(players) || len(players) != len(scores) {
		t.Fatalf("%s unexpected leaderboard rows: %+v", board.Period, board.Leaders)
	}
	for i, row := range board.Leaders {
		if row.Rank != i+1 || row.Score != scores[i] || row.Role.OriginServerID != players[i].card.OriginServerID || row.Role.RoleID != players[i].card.RoleID {
			t.Fatalf("%s rank %d score or original role mismatch: %+v", board.Period, i+1, row)
		}
	}
}

func (f rechargeBoardFixture) tick(t *testing.T, realm int64, at time.Time) {
	t.Helper()
	f.clock.set(at)
	if err := f.service.Tick(f.ctx, realm, f.clock.now()); err != nil {
		t.Fatal(err)
	}
}

func (f rechargeBoardFixture) frozen(t *testing.T, realm int64, key string) json.RawMessage {
	t.Helper()
	var snap []byte
	var settled bool
	if err := f.db.QueryRowContext(f.ctx, `SELECT settled,snapshot_json FROM commercial_settlements WHERE server_id=? AND period_key=?`, realm, key).
		Scan(&settled, &snap); err != nil || !settled || !json.Valid(snap) {
		t.Fatalf("realm %d period %s has no committed freeze: %v", realm, key, err)
	}
	return snap
}

func (f rechargeBoardFixture) buckets(t *testing.T, player deliverySeasonRole, key string, rank, expectedMilestones int) {
	t.Helper()
	var ranks, milestones int
	const query = `SELECT COALESCE(SUM(bucket_key='rank' AND amount=1),0),COALESCE(SUM(bucket_key LIKE 'milestone:%' AND amount=1),0)
	 FROM commercial_buckets WHERE origin_server_id=? AND role_id=? AND period_key=?`
	if err := f.db.QueryRowContext(f.ctx, query, player.card.OriginServerID, player.card.RoleID, key).Scan(&ranks, &milestones); err != nil || ranks != rank || milestones != expectedMilestones {
		t.Fatalf("period %s actual grant locks rank=%d milestones=%d, expected %d/%d: %v", key, ranks, milestones, rank, expectedMilestones, err)
	}
}

func inspectRechargeBoardGold(t *testing.T, c deliveryRequestClient, id int, shards int64) {
	t.Helper()
	var owned []formation.OwnedGeneral
	c.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	if !slices.ContainsFunc(owned, func(g formation.OwnedGeneral) bool { return g.GeneralID == id && g.Stars == 1 }) {
		t.Fatalf("the promised general %d did not reach the official roster", id)
	}
	if balance := c.balances(t)["general_shard_"+strconv.Itoa(id)]; balance != shards {
		t.Fatalf("general %d roster duplicates credited %d shards, expected %d", id, balance, shards)
	}
}

func claimRechargeBoardAttachment(t *testing.T, c deliveryRequestClient, expected []inventory.Delta) {
	t.Helper()
	var inbox mail.Page
	c.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	var matches []mail.Letter
	for _, item := range inbox.Letters {
		if item.Subject == openingRankMail && item.ClaimedAt == nil && slices.Equal(item.Grants, expected) {
			matches = append(matches, item)
		}
	}
	if len(matches) != 1 || matches[0].Category != mail.CategoryRankReward {
		t.Fatalf("expected exactly one unclaimed ranked attachment %+v, found %d", expected, len(matches))
	}
	before := c.balances(t)
	input := map[string]string{"mail_id": strconv.FormatInt(matches[0].ID, 10)}
	var claimed, replay mail.Letter
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &claimed)
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &replay)
	if claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, replay) {
		t.Fatal("rank-reward mail did not return its original claim on replay")
	}
	verifyDeliverySpecialGrants(t, before, c.balances(t), expected)
}

func TestRealWeeklyRechargeTieThresholdAndRotation(t *testing.T) {
	f := makeRechargeBoardFixture(t)
	now := clock.Now()
	opened := clock.DayStart(now).AddDate(0, 0, -4)
	realm := openDeliveryRechargeFixtureRealm(t, f.ctx, f.db, opened)
	b := f.player(t, realm, "weekb")
	a := f.player(t, realm, "weeka")
	c := f.player(t, realm, "weekc")
	d := f.player(t, realm, "weekd")
	start := opened.AddDate(0, 0, 7)
	end, ready := start.AddDate(0, 0, 7), start.AddDate(0, 0, 8)
	period := weeklyCashBoard + ":" + start.Format("20060102")
	if a.card.RoleID <= b.card.RoleID {
		t.Fatal("fixture must have a later ID for the earlier threshold achiever")
	}
	// A payment immediately before the period belongs to the opening board.
	f.pay(t, b.card.Role, "opening-boundary", start.Add(-time.Second), start.Add(-time.Second), false)
	f.paySeries(t, a.card.Role, "weekly-a", 7, start)
	f.paySeries(t, b.card.Role, "weekly-b", 7, start.Add(time.Minute))
	refunded := f.paySeries(t, c.card.Role, "weekly-c", 3, start.Add(2*time.Minute))
	f.pay(t, d.card.Role, "weekly-d", start.Add(3*time.Minute), start.Add(3*time.Minute), false)
	f.pay(t, b.card.Role, "weekly-b-last", end.Add(-time.Minute), end.Add(-time.Minute), false)
	// Exact end time belongs to the following rotation, while the earlier A order may arrive during grace.
	f.pay(t, d.card.Role, "next-week-boundary", end, end, true)
	f.pay(t, a.card.Role, "weekly-a-late", end.Add(-2*time.Minute), end.Add(time.Hour), true)
	f.refund(t, refunded, end.Add(2*time.Hour))
	players := []deliverySeasonRole{a, b, c, d}
	scores := []int64{51840, 51840, 12960, 6480}
	board := f.board(t, a, period)
	assertRechargeBoardOrder(t, board, players, scores)
	if !board.Starts.Equal(start) || !board.Ends.Equal(end) || !board.Ready.Equal(ready) || !slices.Equal(board.Featured, []int{6301, 6201}) ||
		board.Leaders[0].At != end.Add(-2*time.Minute).UnixMicro() || board.Leaders[1].At != end.Add(-time.Minute).UnixMicro() {
		t.Fatalf("wrong week-one schedule, rotation or payment tie timestamps: %+v", board)
	}
	next := f.board(t, d, weeklyCashBoard+":"+end.Format("20060102"))
	assertRechargeBoardOrder(t, next, []deliverySeasonRole{d}, []int64{6480})
	if !slices.Equal(next.Featured, []int{6102, 6203}) {
		t.Fatalf("period boundary did not enter the next authored rotation: %+v", next.Featured)
	}
	f.tick(t, realm, ready.Add(-time.Second))
	assertDeliveryRechargeNotSettled(t, f.ctx, f.db, realm, period)
	f.tick(t, realm, ready)
	f.tick(t, realm, ready)
	frozen := f.frozen(t, realm, period)
	f.buckets(t, a, period, 1, 1)
	f.buckets(t, b, period, 1, 1)
	f.buckets(t, c, period, 0, 0)
	f.buckets(t, d, period, 1, 0)
	claimRechargeBoardAttachment(t, a.route, []inventory.Delta{{Asset: "weapon_soul", Amount: 150}})
	claimRechargeBoardAttachment(t, a.route, nil)
	claimRechargeBoardAttachment(t, b.route, []inventory.Delta{{Asset: "weapon_soul", Amount: 80}})
	claimRechargeBoardAttachment(t, b.route, nil)
	claimRechargeBoardAttachment(t, d.route, []inventory.Delta{{Asset: "red_shard_choice", Amount: 20}, {Asset: "advanced_recruit_token", Amount: 5}})
	a.route = reloginTutorialRole(t, a.route, a.login, a.card)
	b.route = reloginTutorialRole(t, b.route, b.login, b.card)
	inspectRechargeBoardGold(t, a.route, 6301, 300)
	inspectRechargeBoardGold(t, b.route, 6301, 0)
	inspectRechargeBoardGold(t, b.route, 6201, 100)
	f.pay(t, b.card.Role, "weekly-frozen-late", end.Add(-30*time.Second), ready.Add(time.Minute), true)
	assertRechargeBoardOrder(t, f.board(t, a, period), players, scores)
	if string(frozen) != string(f.frozen(t, realm, period)) {
		t.Fatal("a real signed notice after freeze changed the authoritative period")
	}
	t.Log("weekly first rotation: equal 51840 scores, the later-confirmed and later-ID player ranked first by earlier channel payment; rank 3 fell to 12960 after refund, rank 4 retained its own reward")
	t.Log("exact week-end payment entered cycle 2; week-one rank and milestone grants sent once, roster recovered after relogin, and a post-freeze notice did not alter either authoritative rank")
}

func TestRealMergedRechargeIsolatesCutoverAndAwards(t *testing.T) {
	f := makeRechargeBoardFixture(t)
	monday := clock.WeekStart(clock.Now()).AddDate(0, 0, 7)
	cutover := monday.Add(2 * time.Hour)
	opened := monday.AddDate(0, 0, -10)
	source := openDeliveryRechargeFixtureRealm(t, f.ctx, f.db, opened)
	target := openDeliveryRechargeFixtureRealm(t, f.ctx, f.db, opened)
	a := f.player(t, source, "mergea")
	b := f.player(t, target, "mergeb")
	c := f.player(t, source, "mergec")
	d := f.player(t, target, "merged")
	original := a.card.Role
	oldStart := opened.AddDate(0, 0, 7)
	sourcePeriod := weeklyCashBoard + ":" + oldStart.Format("20060102")
	f.paySeries(t, original, "old-source-paid", 7, oldStart.Add(time.Hour))
	assertRechargeBoardOrder(t, f.board(t, a, sourcePeriod), []deliverySeasonRole{a}, []int64{45360})

	mergeRules, err := liveops.LoadMergeRules(f.deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	for city := range 100 {
		if _, err := f.db.ExecContext(f.ctx, `INSERT INTO sheji_cities(server_id,city_id,tier) VALUES(?,?,'normal')`, target, city+1); err != nil {
			t.Fatal(err)
		}
	}
	merge := liveops.NewMergeService(f.db, mergeRules, f.deps.ids, f.deps.mailbox, f.clock.now).WithMergedBoard(f.service.OpenMergedBoard)
	f.clock.set(cutover)
	req := liveops.MergeRequest{BatchID: "recharge-test-" + strconv.FormatInt(a.card.RoleID, 36), Sources: []int64{source, target}, Target: target, ConfirmNeighborhood: true}
	preview, err := merge.Preview(f.ctx, req)
	if err != nil || len(preview.Blockers) != 0 {
		t.Fatalf("merge preview could not use the isolated provinces: %+v %v", preview.Blockers, err)
	}
	var windows int
	if err := f.db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM commercial_merge_windows WHERE server_id=?`, target).Scan(&windows); err != nil || windows != 0 {
		t.Fatalf("preview alone created a merge cash period: count=%d err=%v", windows, err)
	}
	plan, err := merge.Apply(f.ctx, req)
	if err != nil || plan.Stage != "committed" || plan.AppliedAt == nil || !plan.AppliedAt.Equal(cutover) {
		t.Fatalf("actual merge could not commit: stage=%s error=%v", plan.Stage, err)
	}
	if replay, err := merge.Apply(f.ctx, req); err != nil || replay.ID != plan.ID {
		t.Fatalf("the replay changed the actual merge period: %+v %v", replay, err)
	}
	const getWindow = `SELECT COUNT(*),MIN(opened_micros),MIN(id) FROM commercial_merge_windows WHERE server_id=?`
	var micros, windowID int64
	if err := f.db.QueryRowContext(f.ctx, getWindow, target).Scan(&windows, &micros, &windowID); err != nil || windows != 1 || micros != cutover.UnixMicro() || windowID != plan.ID {
		t.Fatalf("actual merge commit did not open exactly one new period at cutover: %d, %d, %d, %v", windows, micros, windowID, err)
	}
	for _, person := range []*deliverySeasonRole{&a, &c} {
		person.route = reloginTutorialRole(t, person.route, person.login, person.card)
		var current account.Status
		person.route.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &current)
		if current.RoleID != person.card.RoleID || current.OriginServerID != source || current.ServerID != target {
			t.Fatalf("formal login did not restore original character under the retained region: %+v", current.RoleCard)
		}
		person.card = current.RoleCard
	}
	period := mergedCashBoard + ":" + strconv.FormatInt(plan.ID, 10)
	end, ready := monday.AddDate(0, 0, 7), monday.AddDate(0, 0, 8)
	board := f.board(t, a, period)
	if board.Board != mergedCashBoard || !board.Starts.Equal(cutover) || !board.Ends.Equal(end) || !board.Ready.Equal(ready) || len(board.Leaders) != 0 ||
		!slices.Equal(board.Featured, []int{6406, 6402, 6403}) {
		t.Fatalf("merged board inherited old score or changed its authored opening schedule: %+v", board)
	}
	f.pay(t, a.card.Role, "new-route-exact-cutover", cutover, cutover.Add(time.Minute), true)
	oldPosted := cutover.Add(10 * time.Minute)
	f.pay(t, original, "delayed-original-before-cutover", cutover.Add(-time.Second), oldPosted, true)
	misrouted := newDeliveryPaymentNotice(original, "wrong-original-at-cutover", "jade_648", 64800)
	misrouted.PaidAt, misrouted.IssuedAt = cutover, oldPosted
	sendDeliveryPaymentNotice(t, f.payments, misrouted).decode(t, http.StatusServiceUnavailable, 50391, nil)
	assertRechargeBoardOrder(t, f.board(t, a, period), []deliverySeasonRole{a}, []int64{6480})
	var orderedOn int64
	const readOrderRealm = `SELECT server_id FROM commercial_orders WHERE origin_server_id=? AND role_id=? AND order_id LIKE ?`
	if err := f.db.QueryRowContext(f.ctx, readOrderRealm, source, a.card.RoleID, "%delayed-original-before-cutover").Scan(&orderedOn); err != nil || orderedOn != source {
		t.Fatalf("late original channel payment lost its original logical server: %d %v", orderedOn, err)
	}

	f.paySeries(t, a.card.Role, "merge-a", 12, cutover.Add(11*time.Minute))
	refunded := f.paySeries(t, b.card.Role, "merge-b", 9, cutover.Add(14*time.Minute))
	f.paySeries(t, c.card.Role, "merge-c", 3, cutover.Add(16*time.Minute))
	f.pay(t, d.card.Role, "merge-d", cutover.Add(17*time.Minute), cutover.Add(17*time.Minute), false)

	// Use the same realm job binding as the normal server to exercise source settlement handoff.
	var commercialJob func(context.Context, time.Time) error
	for _, job := range bindRealmJobs(realmOperations{merge: merge, commercial: f.service}, target, []realmJob{{"liveops_commercial", f.service.Tick}}) {
		if job.Name == "liveops_commercial" {
			commercialJob = job.Run
		}
	}
	if commercialJob == nil {
		t.Fatal("the real realm scheduler omitted the commercial job")
	}
	settle := func(at time.Time) {
		t.Helper()
		f.clock.set(at)
		if err := commercialJob(f.ctx, f.clock.now()); err != nil {
			t.Fatalf("scheduled target and folded-source settlement at %s: %v", at, err)
		}
	}
	settle(cutover.Add(24*time.Hour - time.Second))
	assertDeliveryRechargeNotSettled(t, f.ctx, f.db, source, sourcePeriod)
	settle(cutover.Add(24 * time.Hour))
	settle(cutover.Add(24 * time.Hour))
	var originalRows []struct {
		Role  model.Role `json:"role"`
		Score int64      `json:"score"`
	}
	if err := json.Unmarshal(f.frozen(t, source, sourcePeriod), &originalRows); err != nil || len(originalRows) != 1 ||
		originalRows[0].Score != 51840 || originalRows[0].Role != original {
		t.Fatalf("folded-source board did not preserve the original period and late payment: %+v %v", originalRows, err)
	}
	f.buckets(t, a, sourcePeriod, 1, 1)
	claimRechargeBoardAttachment(t, a.route, []inventory.Delta{{Asset: "weapon_soul", Amount: 150}})
	claimRechargeBoardAttachment(t, a.route, nil)
	inspectRechargeBoardGold(t, a.route, 6301, 300)

	f.pay(t, d.card.Role, "merge-exact-end-excluded", end, end, false)
	f.refund(t, refunded, end.Add(time.Hour))
	players := []deliverySeasonRole{a, b, c, d}
	scores := []int64{84240, 51840, 19440, 6480}
	assertRechargeBoardOrder(t, f.board(t, a, period), players, scores)
	settle(ready.Add(-time.Second))
	assertDeliveryRechargeNotSettled(t, f.ctx, f.db, target, period)
	settle(ready)
	settle(ready)
	f.buckets(t, a, period, 1, 0)
	f.buckets(t, b, period, 1, 0)
	f.buckets(t, c, period, 0, 0)
	f.buckets(t, d, period, 1, 0)
	claimRechargeBoardAttachment(t, a.route, []inventory.Delta{{Asset: "wushuang_stone", Amount: 120}})
	claimRechargeBoardAttachment(t, b.route, []inventory.Delta{{Asset: "wushuang_stone", Amount: 80}})
	claimRechargeBoardAttachment(t, d.route, []inventory.Delta{{Asset: "red_shard_choice", Amount: 25}})
	a.route = reloginTutorialRole(t, a.route, a.login, a.card)
	inspectRechargeBoardGold(t, a.route, 6406, 200)
	inspectRechargeBoardGold(t, b.route, 6402, 100)
	frozen := f.frozen(t, target, period)
	f.pay(t, b.card.Role, "merge-post-freeze-notice", end.Add(-time.Second), ready.Add(time.Minute), true)
	assertRechargeBoardOrder(t, f.board(t, a, period), players, scores)
	if string(frozen) != string(f.frozen(t, target, period)) {
		t.Fatal("merged period changed after confirmation cutoff")
	}
	t.Logf("actual two-realm merge %d opened at %s once; old pre-cutover callback stayed in source, old-route exact-cutover callback was rejected, and the folded-source scheduler settled 51840 under the previous weekly period", plan.ID, cutover.Format(time.RFC3339))
	t.Log("the merged account retained origin and role ID, restored 6406 after relogin, and thresholds paid ranks 1, 2 and 4 once; rank 3 at 19440 got no merged award and post-freeze callback did not alter the snapshot")
}
