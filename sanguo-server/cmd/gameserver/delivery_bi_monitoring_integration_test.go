package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/monitoring"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
	"sanguo-server/internal/sheji"
)

const deliveryBISchema = "sanguo_delivery_bi_role_test"

type deliveryBIDay struct {
	Origin   int64  `json:"origin_server_id"`
	Day      string `json:"day"`
	Complete bool   `json:"day_complete"`
	Active   int64  `json:"active_roles"`
	Created  int64  `json:"created_roles"`
	D1       *int64 `json:"returned_day_1"`
	D7       *int64 `json:"returned_day_7"`
	Growth   int64  `json:"growth_operations"`
	Paid     int64  `json:"paid_orders"`
	Payers   int64  `json:"paying_roles"`
	Gross    string `json:"gross_paid_fen"`
	Refunds  int64  `json:"refunded_orders"`
	Refunded string `json:"refunded_fen"`
	Net      string `json:"net_paid_fen"`
	Upgrades []struct {
		Module int   `json:"module_id"`
		Rank   int   `json:"target_rank"`
		Count  int64 `json:"count"`
	} `json:"growth_upgrades"`
	Costs []struct {
		Module   int    `json:"module_id"`
		Rank     int    `json:"target_rank"`
		Item     string `json:"item_id"`
		Quantity string `json:"quantity"`
	} `json:"growth_item_costs"`
	Tutorial []struct {
		Step      string `json:"step_id"`
		Completed int64  `json:"completed"`
		Seconds   string `json:"elapsed_seconds_total"`
	} `json:"ftue_steps"`
	Levels []struct {
		Level int   `json:"level"`
		Count int64 `json:"count"`
	} `json:"account_level_ups"`
	Occupations []struct {
		CityID int   `json:"city_id"`
		Count  int64 `json:"count"`
	} `json:"first_sheji_occupations"`
	RechargeRank []struct {
		Board string `json:"board"`
		Rank  int    `json:"rank"`
		Count int64  `json:"count"`
		Jade  string `json:"jade_score_sum"`
	} `json:"recharge_rank_changes"`
	Clears []struct {
		Stage      int    `json:"stage_id"`
		Stars      int    `json:"stars"`
		Count      int64  `json:"count"`
		Ticks      string `json:"elapsed_ticks_total"`
		Casualties string `json:"casualties_total"`
	} `json:"campaign_first_clears"`
	Draws []struct {
		Hall    string `json:"hall_id"`
		Quality string `json:"quality"`
		Count   int64  `json:"count"`
		Tracked int64  `json:"pity_tracked_count"`
		Hits    int64  `json:"pity_hit_count"`
	} `json:"recruit_draws"`
	Assets []deliveryBIAsset `json:"asset_flows"`
}

type deliveryBIAsset struct {
	Item string `json:"item_id"`
	In   string `json:"quantity_in"`
	Out  string `json:"quantity_out"`
}

func TestRealPrivateBIAndMonitoring(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	key, paymentKey := os.Getenv("SANGUO_TEST_BI_KEY"), os.Getenv("SANGUO_TEST_BI_PAYMENT_KEY")
	if len(key) < 32 || len(paymentKey) < 32 {
		t.Fatal("the isolated operations and payment test credentials are required")
	}
	ops := deliveryRequestClient{base: "http://127.0.0.1:28097", client: base.client, token: key}
	guest := ops
	guest.token = ""
	now := clock.Now()
	day := now.Format(time.DateOnly)
	const summary = "/api/ops/v1/bi.summary"
	payload := func(origin int64, day string) map[string]any {
		return map[string]any{"origin_server_id": origin, "day": day}
	}
	if actual := base.do(http.MethodPost, summary, payload(1001, day)); actual.status != http.StatusNotFound {
		t.Fatalf("private BI public exposure HTTP %d", actual.status)
	}
	guest.do(http.MethodPost, summary, payload(1001, day)).decode(t, http.StatusUnauthorized, 40199, nil)
	ops.do(http.MethodPost, summary, payload(1001, "bad-day")).decode(t, http.StatusBadRequest, 40098, nil)
	ops.do(http.MethodPost, summary, payload(1001, now.AddDate(0, 0, 1).Format(time.DateOnly))).decode(t, http.StatusBadRequest, 40098, nil)
	ops.do(http.MethodPost, summary, payload(543210, day)).decode(t, http.StatusNotFound, 40498, nil)
	if _, err := db.Exec(`UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))
		WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at)
		VALUES(903,'BI 对照区',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))`); err != nil {
		t.Fatal(err)
	}
	read := func(origin int64, date string) (out deliveryBIDay) {
		reply := ops.do(http.MethodPost, summary, payload(origin, date))
		reply.decode(t, http.StatusOK, 0, &out)
		for _, forbidden := range []string{`"role_id"`, `"order_id"`, `"account_id"`, `"password"`, `"token"`, `"nickname"`, `"case_id"`, `"body_json"`} {
			if strings.Contains(string(reply.Data), forbidden) {
				t.Fatalf("BI leaked the field %s", forbidden)
			}
		}
		return out
	}
	before, otherBefore := read(1001, day), read(903, day)
	upstream, err := url.Parse(base.base)
	if err != nil {
		t.Fatal(err)
	}
	runRealFirstCampaign(t, upstream, nil)
	buyer, _, buyerCard := createDeliveryRole(t, base, 1001, "bipaid")
	buyer.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "bi-trial-skip"}).decode(t, http.StatusOK, 0, nil)
	for _, id := range []string{"bi-first-tutorial-draw", "bi-first-tutorial-draw", "bi-tutorial-draw-new-key"} {
		buyer.post("recruit.draw", recruit.DrawRequest{RequestID: id, HallID: recruit.NormalHall, DrawCount: 1,
			PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
	}
	_, _, otherCard := createDeliveryRole(t, base, 903, "bireg")
	gameToken := ops
	gameToken.token = buyer.token
	gameToken.do(http.MethodPost, summary, payload(1001, day)).decode(t, http.StatusUnauthorized, 40199, nil)
	paid := newDeliveryPaymentNotice(buyerCard.Role, "bi-fixture", "jade_6", 600)
	for i, event := range []string{"paid", "paid", "refunded", "refunded"} {
		if event == "refunded" && paid.RefundAt == nil {
			paid.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
			paid.RefundAt = &paid.IssuedAt
		}
		paid.Event = event
		t.Run("payment-hook-"+strconv.Itoa(i+1), func(t *testing.T) {
			sendSignedBIPayment(t, base, paid, paymentKey).decode(t, http.StatusOK, 0, nil)
		})
	}
	after, other := read(1001, day), read(903, day)
	if after.Day != day || after.Origin != 1001 || after.Complete || after.D1 != nil || after.D7 != nil ||
		after.Active-before.Active != 3 || after.Created-before.Created != 3 || after.Growth-before.Growth != 1 ||
		after.Paid-before.Paid != 1 || after.Payers-before.Payers != 1 || after.Refunds-before.Refunds != 1 ||
		biNumber(t, after.Gross)-biNumber(t, before.Gross) != 600 || biNumber(t, after.Refunded)-biNumber(t, before.Refunded) != 600 || after.Net != before.Net {
		t.Fatalf("daily change active=%d created=%d growth=%d paid=%d payers=%d refunds=%d gross=%s->%s refunded=%s->%s net=%s->%s",
			after.Active-before.Active, after.Created-before.Created, after.Growth-before.Growth, after.Paid-before.Paid,
			after.Payers-before.Payers, after.Refunds-before.Refunds, before.Gross, after.Gross, before.Refunded, after.Refunded, before.Net, after.Net)
	}
	if other.Active-otherBefore.Active != 1 || other.Created-otherBefore.Created != 1 || other.Growth != otherBefore.Growth || other.Paid != otherBefore.Paid {
		t.Fatal("other region failed to stay isolated")
	}
	trackedUpgrade := func(d deliveryBIDay) (count, copper, expbook int64) {
		for _, row := range d.Upgrades {
			if row.Module == 1 && row.Rank == 2 {
				count += row.Count
			}
		}
		for _, row := range d.Costs {
			if row.Module != 1 || row.Rank != 2 {
				continue
			}
			switch row.Item {
			case "copper":
				copper += biNumber(t, row.Quantity)
			case "expbook":
				expbook += biNumber(t, row.Quantity)
			}
		}
		return count, copper, expbook
	}
	beforeUpgrade, beforeCopper, beforeExpbook := trackedUpgrade(before)
	afterUpgrade, afterCopper, afterExpbook := trackedUpgrade(after)
	if afterUpgrade-beforeUpgrade != 1 || afterCopper-beforeCopper != 800 || afterExpbook-beforeExpbook != 150 {
		t.Fatal("committed ranked upgrade or its actual paid items did not reconcile")
	}
	var winsBefore, winsAfter, drawsBefore, drawsAfter, pityBefore, pityAfter, hitsBefore, hitsAfter int64
	for _, row := range before.Clears {
		if row.Stage == 1 {
			winsBefore += row.Count
		}
	}
	for _, row := range after.Clears {
		if row.Stage == 1 {
			winsAfter += row.Count
		}
		if row.Stage < 1 || row.Stars < 1 || biNumber(t, row.Ticks) <= 0 || biNumber(t, row.Casualties) < 0 {
			t.Fatal("first-clear aggregate did not preserve actual replay data")
		}
	}
	for _, row := range before.Draws {
		drawsBefore += row.Count
		pityBefore += row.Tracked
		hitsBefore += row.Hits
	}
	for _, row := range after.Draws {
		drawsAfter += row.Count
		pityAfter += row.Tracked
		hitsAfter += row.Hits
		if row.Hall == "" || row.Quality == "" {
			t.Fatal("recruit aggregate omitted hall or quality")
		}
	}
	if winsAfter-winsBefore != 1 || drawsAfter-drawsBefore != 2 || pityAfter-pityBefore != 2 || hitsAfter != hitsBefore || !slices.ContainsFunc(after.Assets, func(a deliveryBIAsset) bool {
		return a.Item == "copper" && biNumber(t, a.In) > 0 && biNumber(t, a.Out) > 0
	}) {
		t.Fatal("campaign/recruit replays or committed asset flows do not reconcile")
	}
	t.Log("same-day signed pay plus duplicate and confirmed full refund plus duplicate: one paid order, one payer, gross 600 fen, refunded 600 fen, net delta 0")
	t.Log("selected/reselected roles counted once per Shanghai date; original-server 903 totals isolated; one growth commit to rank 2 with 800 copper and 150 expbook, one first-clear replay aggregate")
	t.Log("two real tutorial draws have observed non-guarantee outcomes; the same request and a new key for the same tutorial both reused the reward without increasing draw count")

	cohortDate := clock.DayStart(now.AddDate(0, 0, -9))
	old := read(903, cohortDate.Format(time.DateOnly))
	if !old.Complete || old.D1 == nil || old.D7 == nil {
		t.Fatal("mature cohort must report D1 and D7, including zero")
	}
	cohortTx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer cohortTx.Rollback()
	if _, err := cohortTx.Exec(`UPDATE players SET created_at=? WHERE player_id=? AND origin_server_id=903`, cohortDate.UTC(), otherCard.RoleID); err != nil {
		t.Fatal(err)
	}
	day1, day7 := deliveryBIDayKey(t, cohortDate.AddDate(0, 0, 1)), deliveryBIDayKey(t, cohortDate.AddDate(0, 0, 7))
	if _, err := cohortTx.Exec(`INSERT INTO game_role_activity_days(id,server_id,origin_server_id,role_id,day_key) VALUES(?,903,903,?,?),(?,903,903,?,?)`,
		otherCard.RoleID, otherCard.RoleID, day1, -otherCard.RoleID, otherCard.RoleID, day7); err != nil {
		t.Fatal(err)
	}
	if err := cohortTx.Commit(); err != nil {
		t.Fatal(err)
	}
	returned := read(903, cohortDate.Format(time.DateOnly))
	if returned.D1 == nil || returned.D7 == nil || returned.Created-old.Created != 1 || *returned.D1-*old.D1 != 1 || *returned.D7-*old.D7 != 1 {
		t.Fatal("historical fixture did not reconcile the Shanghai-midnight cohort and D1/D7 observations")
	}
	t.Log("dated MySQL fixture at Shanghai midnight contributed one historical role to the observed D1 and D7 cohorts")
	for _, check := range []struct {
		client deliveryRequestClient
		status int
	}{{base, http.StatusNotFound}, {guest, http.StatusUnauthorized}, {gameToken, http.StatusUnauthorized}, {ops, http.StatusOK}} {
		req, err := http.NewRequest(http.MethodGet, check.client.base+"/metrics", nil)
		if err != nil {
			t.Fatal(err)
		}
		if check.client.token != "" {
			req.Header.Set("Authorization", "Bearer "+check.client.token)
		}
		resp, err := base.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != check.status {
			t.Fatalf("metrics HTTP=%d want %d", resp.StatusCode, check.status)
		}
		if check.status == http.StatusOK {
			for _, mark := range []string{"sanguo_game_mysql_up 1", "sanguo_game_redis_up 1", "sanguo_game_chat_outbox_available 1", "sanguo_game_go_allocated_bytes_total ",
				`sanguo_game_http_duration_seconds_count{route="GET /api/game/v1/liveops.stream",outcome="upgrade"}`, "sanguo_game_schedule_duration_seconds_count{"} {
				if !strings.Contains(string(body), mark) {
					t.Errorf("metrics sample did not contain %s", mark)
				}
			}
		}
	}
	t.Log("private Bearer required, game listener returns 404 for both routes; authenticated sample includes SQL/Redis availability, scheduler latency and the actual TLS WSS handoff")
}

func biNumber(t *testing.T, raw string) int64 {
	t.Helper()
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("invalid exact aggregate %q", raw)
	}
	return value
}

func deliveryBIDayKey(t *testing.T, at time.Time) int64 {
	t.Helper()
	return biNumber(t, at.Format("20060102"))
}

func TestRealBIMonitoringDependencyErrors(t *testing.T) {
	_, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	// A client with an unsatisfiable destination exercises the real Redis error path without changing the test instance.
	unavailable := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0", DialTimeout: time.Second, MaxRetries: -1})
	t.Cleanup(func() { _ = unavailable.Close() })
	closedReports, err := sql.Open("mysql", os.Getenv("SANGUO_TEST_BI_MYSQL_DSN"))
	if err != nil {
		t.Fatal("could not initialize the isolated report pool")
	}
	if err := closedReports.Close(); err != nil {
		t.Fatal(err)
	}
	handler := monitoring.New().Route(monitoring.Dependencies{
		GameDB: db,
		PingRedis: func(ctx context.Context) error {
			return unavailable.Ping(ctx).Err()
		},
		PendingOutbox: func(ctx context.Context) (int64, error) {
			var n int64
			err := closedReports.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_chat_outbox WHERE published=FALSE`).Scan(&n)
			return n, err
		},
	})
	metrics := httptest.NewRecorder()
	handler.ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, expected := range []string{"sanguo_game_mysql_up 1\n", "sanguo_game_redis_up 0\n", "sanguo_game_chat_outbox_available 0\n"} {
		if !strings.Contains(metrics.Body.String(), expected) {
			t.Errorf("expected metrics availability sample %q", expected)
		}
	}
	if strings.Contains(metrics.Body.String(), "sanguo_game_chat_outbox_pending") {
		t.Fatal("failed query returned an apparent zero backlog")
	}
	bi := httptest.NewRecorder()
	operations.BIRoute(closedReports).ServeHTTP(bi, httptest.NewRequest(http.MethodPost, "/api/ops/v1/bi.summary",
		strings.NewReader(`{"origin_server_id":1001,"day":"`+clock.Now().Format(time.DateOnly)+`"}`)))
	if bi.Code != http.StatusServiceUnavailable || strings.Contains(bi.Body.String(), "database is closed") {
		t.Fatalf("BI failure was not reported safely: HTTP %d", bi.Code)
	}
	t.Log("actual Redis connect refusal surfaced redis_up=0; closed read-only SQL pool omitted unavailable backlog and returned BI HTTP 503; gameplay MySQL stayed up")
}

func TestRealBIRoleEvents(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	ops := deliveryRequestClient{base: "http://127.0.0.1:28097", client: base.client, token: os.Getenv("SANGUO_TEST_BI_KEY")}
	if len(ops.token) < 32 {
		t.Fatal("the isolated operations test credential is required")
	}
	const origin int64 = 905
	if _, err := db.Exec(`INSERT INTO game_servers(server_id,server_name,status,opened_at) VALUES(905,'新手流程首日对照',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 1 MINUTE))
		AS incoming ON DUPLICATE KEY UPDATE opened_at=incoming.opened_at`); err != nil {
		t.Fatal(err)
	}
	day := clock.Now().Format(time.DateOnly)
	read := func() (out deliveryBIDay) {
		ops.do(http.MethodPost, "/api/ops/v1/bi.summary", map[string]any{"origin_server_id": origin, "day": day}).decode(t, http.StatusOK, 0, &out)
		return out
	}
	before := read()
	continued, naturalRole := progressDeliveryTutorial(t, base, origin, "trial")
	var status account.Status
	continued.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	rows, err := db.Query(`SELECT step_id FROM game_bi_ftue_steps WHERE origin_server_id=? AND role_id=? AND completed_at IS NOT NULL ORDER BY step_id`, origin, naturalRole.RoleID)
	if err != nil {
		t.Fatal(err)
	}
	var complete []string
	for rows.Next() {
		var step string
		if err := rows.Scan(&step); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		complete = append(complete, step)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(complete, []string{"deploy", "first_draw", "ten_draw", "terrain", "trial"}) || status.Tutorial.Step != "home" {
		t.Fatalf("five formal FTUE transitions and pending home step expected, found %v and %q", complete, status.Tutorial.Step)
	}
	grantDeliveryBIEndTutorial(t, ops, continued, naturalRole)
	for stage := 9; stage <= 23; stage++ {
		if stage == 9 || stage == 16 {
			upgradeDeliveryBILineup(t, continued, 16)
		}
		clearTutorialCampaignStage(t, continued, stage, "")
	}
	continued.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.Tutorial.Step != "city" || !status.Tutorial.Available {
		t.Fatalf("natural stage 23 did not unlock the city guide: level=%d step=%+v", status.Level, status.Tutorial)
	}
	upgradeDeliveryBILineup(t, continued, 25)
	copyDeliveryConflictFormation(t, continued, formation.Sheji, 6, "bi-natural-city-defense")
	naturalCity := captureDeliveryBICity(t, continued, naturalRole, "bi-natural-city")
	var naturalCompleted int
	if err := db.QueryRow(`SELECT COUNT(*) FROM game_bi_ftue_steps WHERE origin_server_id=? AND role_id=? AND completed_at IS NOT NULL`,
		origin, naturalRole.RoleID).Scan(&naturalCompleted); err != nil || naturalCompleted != 7 {
		t.Fatalf("all seven natural FTUE timings expected, got %d: %v", naturalCompleted, err)
	}
	var observedMax, observedUpgrades int
	if err := db.QueryRow(`SELECT MAX(fact_value),COUNT(*) FROM game_bi_role_events WHERE origin_server_id=? AND role_id=? AND event_kind='account_level_up'`,
		origin, naturalRole.RoleID).Scan(&observedMax, &observedUpgrades); err != nil || observedMax != status.Level || observedUpgrades < 2 {
		t.Fatalf("level telemetry max=%d count=%d public level=%d: %v", observedMax, observedUpgrades, status.Level, err)
	}

	paused, login, pauseRole := createDeliveryRole(t, base, origin, "biftue")
	tutorialInterval := func() (time.Time, sql.NullTime) {
		t.Helper()
		var start time.Time
		var end sql.NullTime
		err := db.QueryRow(`SELECT started_at,completed_at FROM game_bi_ftue_steps WHERE origin_server_id=? AND role_id=? AND step_id='trial'`, origin, pauseRole.RoleID).
			Scan(&start, &end)
		if err != nil {
			t.Fatal(err)
		}
		return start, end
	}
	started, end := tutorialInterval()
	if end.Valid {
		t.Fatal("new role already completed trial")
	}
	time.Sleep(1100 * time.Millisecond)
	paused = reloginTutorialRole(t, paused, login, pauseRole)
	if resumed, end := tutorialInterval(); !resumed.Equal(started) || end.Valid {
		t.Fatal("re-login reset the trial start timestamp")
	}
	trial := pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "bi-trial-resume"}
	paused.post("pve.command", trial).decode(t, http.StatusOK, 0, nil)
	_, done := tutorialInterval()
	paused.post("pve.command", trial).decode(t, http.StatusOK, 0, nil)
	_, replayed := tutorialInterval()
	if !done.Valid || !replayed.Valid || !done.Time.Equal(replayed.Time) || done.Time.Sub(started) < time.Second {
		t.Fatal("resumed trial duration was lost or overwritten on replay")
	}

	player, _, cityRole := createDeliveryRole(t, base, 1001, "bicity")
	seedDeliveryDailyRole(t, db, cityRole.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, player, "bi-city-lineup", 6, 6401)
	copyDeliveryConflictFormation(t, player, formation.Sheji, 6, "bi-city-defense")
	first := captureDeliveryBICity(t, player, cityRole, "bi-city-1")
	captureDeliveryBICity(t, player, cityRole, "bi-city-2")
	var firstID, firstCount int
	if err := db.QueryRow(`SELECT MIN(fact_value),COUNT(*) FROM game_bi_role_events WHERE origin_server_id=? AND role_id=? AND event_kind='first_sheji_occupy'`,
		cityRole.OriginServerID, cityRole.RoleID).Scan(&firstID, &firstCount); err != nil || firstID != first || firstCount != 1 {
		t.Fatalf("expected one real first-occupation fact, got city=%d count=%d: %v", firstID, firstCount, err)
	}
	after := read()
	var countBefore, countAfter, cityBefore, cityAfter, trialBefore, trialAfter, secondsBefore, secondsAfter int64
	for _, group := range before.Levels {
		countBefore += group.Count
	}
	for _, group := range after.Levels {
		countAfter += group.Count
	}
	for _, group := range before.Occupations {
		cityBefore += group.Count
	}
	for _, group := range after.Occupations {
		cityAfter += group.Count
	}
	for _, step := range before.Tutorial {
		if step.Step == "trial" {
			trialBefore, secondsBefore = step.Completed, biNumber(t, step.Seconds)
		}
	}
	for _, step := range after.Tutorial {
		if step.Step == "trial" {
			trialAfter, secondsAfter = step.Completed, biNumber(t, step.Seconds)
		}
	}
	if countAfter-countBefore != int64(observedUpgrades) || cityAfter-cityBefore != 1 || trialAfter-trialBefore != 2 || secondsAfter-secondsBefore < 1 {
		t.Fatal("daily aggregates did not reconcile real level events, first occupation and resumed trial durations")
	}
	t.Logf("formal path completed all seven FTUE timing rows through city %d; interrupted trial reused start and reported %v", naturalCity, done.Time.Sub(started).Truncate(time.Millisecond))
	t.Logf("real campaign reported %d level changes through level %d; two wins and replays for separate role reported a single first occupation, city=%d", observedUpgrades, status.Level, first)
}

func grantDeliveryBIEndTutorial(t *testing.T, ops, player deliveryRequestClient, role account.RoleCard) {
	t.Helper()
	batch := operations.Batch{BatchID: "bi-ftue-fixture-" + strconv.FormatInt(role.RoleID, 36), ServerID: role.ServerID, Scope: "roles",
		Recipients: []operations.Recipient{{OriginServerID: role.OriginServerID, RoleID: role.RoleID}}, Subject: "BI 测试后段养成材料",
		Grants: []inventory.Delta{{Asset: "copper", Amount: 100_000_000}, {Asset: "expbook", Amount: 4_000_000}}}
	var preview operations.Preview
	ops.do(http.MethodPost, "/api/ops/v1/batches.preview", batch).decode(t, http.StatusOK, 0, &preview)
	ops.do(http.MethodPost, "/api/ops/v1/batches.commit", operations.Commit{Batch: batch, PreviewHash: preview.PreviewHash}).decode(t, http.StatusOK, 0, nil)
	claimDeliveryImperialMail(t, player, batch.Subject, mail.CategorySystem, batch.Grants)
	t.Log("after natural first clear of stage 8, a targeted operations test mail funded formal growth upgrades; no FTUE timestamps or progression were inserted by the fixture")
}

func upgradeDeliveryBILineup(t *testing.T, player deliveryRequestClient, target int) {
	t.Helper()
	var state account.Status
	player.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &state)
	var presets []formation.Preset
	player.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	pve := slices.IndexFunc(presets, func(p formation.Preset) bool { return p.Mode == formation.PVE })
	if pve < 0 || len(presets[pve].Draft.Squads) != 1 || len(presets[pve].Draft.Squads[0].Members) < 6 {
		t.Fatal("expected a formal six-unit campaign lineup")
	}
	var owned []formation.OwnedGeneral
	player.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	for _, member := range presets[pve].Draft.Squads[0].Members {
		i := slices.IndexFunc(owned, func(g formation.OwnedGeneral) bool { return g.InstanceID == member.GeneralInstanceID })
		if i < 0 {
			t.Fatal("fixture lineup member not present in official roster")
		}
		upgradeTutorialHero(t, player, owned[i].GeneralID, 1, min(state.Level, target), "")
	}
}

func captureDeliveryBICity(t *testing.T, player deliveryRequestClient, role account.RoleCard, requestID string) int {
	t.Helper()
	var all sheji.Result
	player.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &all)
	index := slices.IndexFunc(all.Cities, func(c sheji.CityView) bool { return c.Owner == nil && c.Tier == "normal" })
	if index < 0 {
		t.Fatal("no neutral normal test city")
	}
	city := all.Cities[index]
	cmd := sheji.Command{Action: "challenge", City: city.ID, Version: &city.Version, RequestID: requestID}
	for range 2 {
		var result sheji.Result
		player.post("sheji.command", cmd).decode(t, http.StatusOK, 0, &result)
		if result.Outcome != "win" || result.City == nil || result.City.Owner == nil || *result.City.Owner != role.Role {
			t.Fatalf("actual city challenge %s did not return the committed occupation: %s", requestID, result.Outcome)
		}
	}
	return city.ID
}

func sendSignedBIPayment(t *testing.T, client deliveryRequestClient, notice liveops.PaymentNotice, key string) deliveryResponse {
	t.Helper()
	raw, err := json.Marshal(notice)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte("sanguo-payment-v1\n"))
	_, _ = mac.Write(raw)
	return sendDeliveryPayment(t, client, raw, "v1="+hex.EncodeToString(mac.Sum(nil)))
}

func TestRealBIRechargeRankChanges(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	key := os.Getenv("SANGUO_TEST_BI_PAYMENT_KEY")
	ops := deliveryRequestClient{base: "http://127.0.0.1:28097", client: base.client, token: os.Getenv("SANGUO_TEST_BI_KEY")}
	if len(key) < 32 || len(ops.token) < 32 {
		t.Fatal("the isolated operations and payment test credentials are required")
	}
	const region = 904
	if _, err := db.Exec(`INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at)
		VALUES(904,'充值榜 BI 对照区',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))`); err != nil {
		t.Fatal(err)
	}
	read := func() (out deliveryBIDay) {
		ops.do(http.MethodPost, "/api/ops/v1/bi.summary", map[string]any{"origin_server_id": region, "day": clock.Now().Format(time.DateOnly)}).
			decode(t, http.StatusOK, 0, &out)
		return out
	}
	before := read()
	_, _, lower := createDeliveryRole(t, base, region, "biranka")
	_, _, higher := createDeliveryRole(t, base, region, "birankb")
	low := newDeliveryPaymentNotice(lower.Role, "bi-rank-low", "jade_6", 600)
	high := newDeliveryPaymentNotice(higher.Role, "bi-rank-high", "jade_30", 3000)
	for _, note := range []liveops.PaymentNotice{low, high} {
		for range 2 {
			sendSignedBIPayment(t, base, note, key).decode(t, http.StatusOK, 0, nil)
		}
	}
	for _, note := range []liveops.PaymentNotice{high, low} {
		note.Event = "refunded"
		note.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
		note.RefundAt = &note.IssuedAt
		for range 2 {
			sendSignedBIPayment(t, base, note, key).decode(t, http.StatusOK, 0, nil)
		}
	}
	after := read()
	type position struct {
		board string
		rank  int
	}
	type summary struct{ moves, score int64 }
	delta := make(map[position]summary)
	for _, row := range before.RechargeRank {
		delta[position{row.Board, row.Rank}] = summary{-row.Count, -biNumber(t, row.Jade)}
	}
	for _, row := range after.RechargeRank {
		p := position{row.Board, row.Rank}
		old := delta[p]
		delta[p] = summary{old.moves + row.Count, old.score + biNumber(t, row.Jade)}
	}
	boards := 0
	for p, change := range delta {
		if p.rank == 1 && change.moves > 0 {
			boards++
			if change != (summary{3, 420}) || delta[position{p.board, 2}] != (summary{1, 60}) {
				t.Fatalf("board %s rank changes differ from actual holder and Dragon Jade deltas: %+v", p.board, delta)
			}
		}
	}
	if boards == 0 {
		t.Fatal("signed payments did not change a real active recharge board")
	}
	if after.Paid-before.Paid != 2 || after.Refunds-before.Refunds != 2 || after.Net != before.Net {
		t.Fatal("ranking fixture finance did not reconcile")
	}
	t.Logf("%d active recharge boards each recorded rank 1 as 60 → 300 → 60 and rank 2 once at 60 from two signed payments and two full refunds; exact replays added zero facts", boards)
}
