package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/arena"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

type deliveryDailyBudgetChest struct {
	Points int               `json:"points"`
	Grants []inventory.Delta `json:"grants"`
}

func TestRealDailyActivityCurrencyBudget(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_ECONOMY_DAILY_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	player, login, card := createDeliveryRole(t, base, 1001, "econ")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401, 6101, 6201, 6301, 6102, 6202})
	var rewards struct {
		DailyChests []deliveryDailyBudgetChest `json:"daily_chests"`
	}
	readFullCampaignConfig(t, "tasks_rewards.json", &rewards)
	var budget struct {
		Budget struct {
			ActivityDailyGold int64 `json:"activity_daily_gold"`
		} `json:"budget"`
	}
	readFullCampaignConfig(t, "economy.json", &budget)
	if budget.Budget.ActivityDailyGold != 500 || len(rewards.DailyChests) != 5 {
		t.Fatalf("expected five activity chests and 500 gold, got %d/%d", len(rewards.DailyChests), budget.Budget.ActivityDailyGold)
	}
	opening := player.balances(t)
	var ledgerID int64
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM currency_ledger WHERE origin_server_id=? AND player_id=?`,
		card.OriginServerID, card.RoleID).Scan(&ledgerID)
	if err != nil {
		t.Fatal(err)
	}
	day := readPlayerTasks(t, player).BusinessDay
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "budget-trial"})
	player.post("recruit.draw", recruit.DrawRequest{RequestID: "budget-draw", HallID: recruit.NormalHall,
		TutorialTrigger: recruit.FirstSingle, PaymentMethod: recruit.PayFree, DrawCount: 1}).decode(t, http.StatusOK, 0, nil)
	assertDeliveryBudgetPoints(t, player, day, 15)
	locked := liveops.TaskClaim{RequestID: "budget-premature", Scope: liveops.TaskDailyChest, Key: "20", Day: day}
	lockedAssets := player.balances(t)
	player.post("liveops.tasks.claim", locked).decode(t, http.StatusConflict, 48003, nil)
	if !maps.Equal(lockedAssets, player.balances(t)) {
		t.Fatal("claiming an unopened activity chest changed wallet balances")
	}

	var campaign deliveryCampaignCatalog
	var progression deliveryFullCampaignRules
	readFullCampaignConfig(t, "campaign.json", &campaign)
	readFullCampaignConfig(t, "pve_dungeons.json", &progression)
	if len(campaign.Elite) == 0 {
		t.Fatal("configured elite route is missing")
	}
	saveDeliveryFormation(t, player, "budget-pve", 6, 6401)
	for stage := 1; stage <= max(campaign.Elite[0].Unlock, progression.Main.Tutorial.Stage); stage++ {
		var reference string
		if stage == progression.Main.Tutorial.Stage {
			started := readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "start", Stage: stage, RequestID: "budget-campaign-loan"})
			reference = readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "ignite", Stage: stage,
				RequestID: "budget-campaign-ignite", Reference: started.Reference}).Reference
			if reference == "" {
				t.Fatal("the official tutorial battle did not return an ignited reference")
			}
		}
		clearTutorialCampaignStage(t, player, stage, reference)
	}
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "sweep", Stage: 1, Count: 3, RequestID: "budget-equipment-via-sweep"})
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "afk", Action: "quick", RequestID: "budget-afk-quick"})
	assertDeliveryBudgetPoints(t, player, day, 40)
	for _, chest := range rewards.DailyChests[:2] {
		claimDeliveryBudgetChest(t, db, card.Role, player, player, day, chest, "first")
	}

	for _, dungeon := range []string{"training", "treasury"} {
		for _, action := range []string{"challenge", "sweep"} {
			result := readDeliverySpecialPVE(t, player, pve.Command{Mode: "daily", Action: action, Key: dungeon,
				Difficulty: 1, RequestID: "budget-daily-" + dungeon + "-" + action})
			if len(result.Rewards) == 0 {
				t.Fatalf("official %s %s did not clear the resource stage", dungeon, action)
			}
		}
	}
	assertDeliveryBudgetPoints(t, player, day, 60)
	claimDeliveryBudgetChest(t, db, card.Role, player, player, day, rewards.DailyChests[2], "first")

	for n := range 3 {
		practice := doDeliveryHistoryArenaCommand(t, player, arena.Command{Action: "practice", RequestID: fmt.Sprintf("budget-practice-%d", n)})
		if !practice.Practice || practice.Replay == nil {
			t.Fatal("unranked practice must return a real replay")
		}
	}
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "elite", Action: "challenge", Stage: campaign.Elite[0].ID, RequestID: "budget-elite"})
	assertDeliveryBudgetPoints(t, player, day, 80)
	claimDeliveryBudgetChest(t, db, card.Role, player, player, day, rewards.DailyChests[3], "first")

	readDeliverySpecialPVE(t, player, pve.Command{Mode: "tower", Action: "challenge", Stage: 1, RequestID: "budget-tower"})
	full := assertDeliveryBudgetPoints(t, player, day, 100)
	for _, goal := range full.DailyTasks {
		if !goal.Complete {
			t.Fatalf("actual gameplay missed daily goal %s: %+v", goal.ID, goal)
		}
	}
	last := rewards.DailyChests[4]
	firstClaim, firstReceipt := claimDeliveryBudgetChest(t, db, card.Role, player, player, day, last, "first")
	doDeliveryHistoryArenaCommand(t, player, arena.Command{Action: "practice", RequestID: "budget-practice-continued"})
	assertDeliveryBudgetPoints(t, player, day, 100)
	settled := player.balances(t)
	player = reloginTutorialRole(t, player, login, card)
	for _, chest := range assertDeliveryBudgetPoints(t, player, day, 100).DailyChests {
		if !chest.Claimed {
			t.Fatalf("relogin lost claimed activity chest %s", chest.ID)
		}
	}
	var reopened liveops.TaskClaimResult
	player.post("liveops.tasks.claim", firstClaim).decode(t, http.StatusOK, 0, &reopened)
	if !reflect.DeepEqual(firstReceipt, reopened) || !maps.Equal(settled, player.balances(t)) {
		t.Fatal("password relogin/selection or same-key replay changed activity payout")
	}
	verifyDeliveryActivityGold(t, db, card.Role, 500, 15)
	reconcileDeliveryEconomicWallet(t, ctx, db, card.Role, ledgerID, opening, settled)
	t.Logf("role=%d day=%d: completed all 10 goals by real login/draw, campaign, AFK, training/treasury, arena practice, elite and tower; all 5 chests restored at re-login", card.RoleID, day)
	checkDeliveryBudgetTomorrow(t, ctx, db, player, card.Role, day, firstClaim, firstReceipt, rewards.DailyChests)
}

func assertDeliveryBudgetPoints(t *testing.T, c deliveryRequestClient, day, want int) liveops.TasksStatus {
	t.Helper()
	status := readPlayerTasks(t, c)
	if status.DailyPoints != want || status.BusinessDay != day {
		var progress []string
		for _, goal := range status.DailyTasks {
			progress = append(progress, fmt.Sprintf("%s:%d/%d", goal.ID, goal.Progress, goal.Target))
		}
		t.Fatalf("business day/points=%d/%d, want %d/%d; %v", status.BusinessDay, status.DailyPoints, day, want, progress)
	}
	return status
}

func claimDeliveryBudgetChest(t *testing.T, db *sql.DB, role model.Role, tasks, wallet deliveryRequestClient,
	day int, chest deliveryDailyBudgetChest, run string) (liveops.TaskClaim, liveops.TaskClaimResult) {
	t.Helper()
	before := wallet.balances(t)
	key := strconv.Itoa(chest.Points)
	claim := liveops.TaskClaim{RequestID: "budget-" + run + "-" + key, Scope: liveops.TaskDailyChest, Key: key, Day: day}
	var original, replay, duplicate liveops.TaskClaimResult
	tasks.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &original)
	tasks.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &replay)
	otherKey := claim
	otherKey.RequestID += "-another"
	tasks.post("liveops.tasks.claim", otherKey).decode(t, http.StatusOK, 0, &duplicate)
	changed := claim
	changed.Key = "120"
	tasks.post("liveops.tasks.claim", changed).decode(t, http.StatusConflict, 48004, nil)
	if original.Already || original.Day != day || !slices.Equal(original.Claims, []string{key}) ||
		!slices.Equal(original.Grants, chest.Grants) || !reflect.DeepEqual(original, replay) || !duplicate.Already || len(duplicate.Grants) != 0 {
		t.Fatalf("chest %s day %d failed exact grants and same/new key semantics: %+v %+v %+v", key, day, original, replay, duplicate)
	}
	for _, reward := range chest.Grants {
		before[reward.Asset] += reward.Amount
	}
	if !maps.Equal(before, wallet.balances(t)) {
		t.Fatalf("chest %s day %d did not settle each configured asset exactly once", key, day)
	}
	identity := sha256.Sum256([]byte(liveops.TaskDailyChest + "\x00" + key + "\x00" + strconv.Itoa(day)))
	checkDeliverySpecialLedger(t, db, role, "tasks:"+base64.RawURLEncoding.EncodeToString(identity[:]), chest.Grants)
	t.Logf("activity day=%d chest=%s: %+v; identical replay preserved receipt, changed payload rejected, new request granted zero", day, key, chest.Grants)
	return claim, original
}

func verifyDeliveryActivityGold(t *testing.T, db *sql.DB, role model.Role, expected int64, rowsExpected int) {
	t.Helper()
	var sum int64
	var rows, awards int
	err := db.QueryRow(`SELECT COALESCE(SUM(CASE WHEN currency_type='gold' THEN delta ELSE 0 END),0),COUNT(*),COUNT(DISTINCT request_id)
		FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND reason='liveops.tasks.daily_chest'`,
		role.OriginServerID, role.RoleID).Scan(&sum, &rows, &awards)
	if err != nil || sum != expected || rows != rowsExpected || awards != rowsExpected/3 {
		t.Fatalf("activity-only ledger gold=%d rows=%d awards=%d (want %d/%d/%d): %v", sum, rows, awards, expected, rowsExpected, rowsExpected/3, err)
	}
}

func reconcileDeliveryEconomicWallet(t *testing.T, ctx context.Context, db *sql.DB, role model.Role, checkpoint int64, before, after map[string]int64) {
	t.Helper()
	const query = `SELECT currency_type,SUM(delta) FROM currency_ledger
		WHERE origin_server_id=? AND player_id=? AND id>? AND balance_scope='wallet'
		AND currency_type IN ('dragon_jade','gold','copper','sheji_coins','sandtable_merit','imperial_seal') GROUP BY currency_type`
	rows, err := db.QueryContext(ctx, query, role.OriginServerID, role.RoleID, checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ledger := make(map[string]int64)
	for rows.Next() {
		var asset string
		var delta int64
		if err := rows.Scan(&asset, &delta); err != nil {
			t.Fatal(err)
		}
		ledger[asset] = delta
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{inventory.DragonJade, inventory.Gold, inventory.Copper, inventory.ShejiCoins, inventory.SandtableMerit, inventory.ImperialSeal} {
		if after[asset]-before[asset] != ledger[asset] {
			t.Fatalf("wallet %s delta=%d, source ledger sum=%d", asset, after[asset]-before[asset], ledger[asset])
		}
		t.Logf("wallet %s: %d→%d, ledger delta=%d", asset, before[asset], after[asset], ledger[asset])
	}
}

func checkDeliveryBudgetTomorrow(t *testing.T, ctx context.Context, db *sql.DB, player deliveryRequestClient, role model.Role,
	daysFirst int, previous liveops.TaskClaim, previousReceipt liveops.TaskClaimResult, chests []deliveryDailyBudgetChest) {
	t.Helper()
	assets, ids := openDeliverySpecialAssets(t, db)
	configDir := filepath.Join("..", "..", "configs")
	rules, err := liveops.LoadTaskRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	accountRules, err := account.LoadRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	localNext := clock.DayStart(clock.Now()).AddDate(0, 0, 1).Add(8 * time.Hour)
	now := func() time.Time { return localNext }
	y, m, d := localNext.In(clock.Location()).Date()
	next := y*10000 + int(m)*100 + d
	if next <= daysFirst {
		t.Fatal("tomorrow's business date did not advance")
	}
	accounts := account.NewService(account.NewMySQLRepo(db), assets, nil, ids, now, accountRules)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, now)
	tasks := liveops.NewTaskService(rules, liveops.NewTaskMySQLRepo(db, ids), accounts, assets, mailbox, now)
	mux := http.NewServeMux()
	liveops.NewTaskHandler(tasks).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if token, ok := gamehttp.Bearer(r.Header.Get("Authorization")); ok && token == player.token {
				r = r.WithContext(gamehttp.WithRole(r.Context(), role))
			}
			next(w, r)
		}
	})
	clocked := httptest.NewServer(mux)
	t.Cleanup(clocked.Close)
	c := player
	c.base, c.client = clocked.URL, clocked.Client()
	for _, chest := range assertDeliveryBudgetPoints(t, c, next, 0).DailyChests {
		if chest.Complete || chest.Claimed {
			t.Fatalf("new business day retained progress for chest %s", chest.ID)
		}
	}
	before := player.balances(t)
	var oldReplay liveops.TaskClaimResult
	c.post("liveops.tasks.claim", previous).decode(t, http.StatusOK, 0, &oldReplay)
	if !reflect.DeepEqual(previousReceipt, oldReplay) {
		t.Fatal("cross-day replay did not return the old receipt unchanged")
	}
	stale := previous
	stale.RequestID = "budget-clock-stale"
	c.post("liveops.tasks.claim", stale).decode(t, http.StatusConflict, 48003, nil)
	if !maps.Equal(before, player.balances(t)) {
		t.Fatal("stale-date claims or their replay changed wallet balances on the next day")
	}
	// Day one is earned in the deployed gameserver. The clock harness injects only next-day progress
	// so reset and ledger behavior run on the same SQL rows without waiting for the wall clock.
	event := liveops.TaskEvent{ID: "delivery-budget-tomorrow-progress", At: localNext, Progress: []liveops.TaskProgress{
		{Metric: "login", Amount: 1}, {Metric: "afk_claim", Amount: 1}, {Metric: "normal_draws", Amount: 1},
		{Metric: "main_sweep", Amount: 5}, {Metric: "dungeon_clear", Amount: 4},
		{Metric: "training_dungeon_clear", Amount: 1}, {Metric: "arena_unranked_drill_completed", Amount: 3},
		{Metric: "elite_clear", Amount: 1}, {Metric: "tower_challenge", Amount: 1},
	}}
	if err := tasks.Record(ctx, role, event); err != nil {
		t.Fatal(err)
	}
	assertDeliveryBudgetPoints(t, c, next, 100)
	for _, chest := range chests {
		claimDeliveryBudgetChest(t, db, role, c, player, next, chest, "next")
	}
	verifyDeliveryActivityGold(t, db, role, 1000, 30)
	t.Logf("clock fixture advanced to business day %d on the same MySQL role; previous day receipt replay persisted, stale new key was rejected, today's 5 grants added exactly 500 gold", next)
}
