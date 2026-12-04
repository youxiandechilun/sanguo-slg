package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pkg/clock"
)

func TestRealUnityTasksDailyAndOpeningWindow(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_TASK_UI_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	player, credentials, role := createDeliveryRole(t, base, 1001, "uitask")
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := liveops.LoadTaskRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	at := &deliverySeasonClock{}
	at.set(clock.Now().Add(time.Second))
	service := liveops.NewTaskService(rules, liveops.NewTaskMySQLRepo(db, deps.ids), deps.accounts, deps.assets, deps.mailbox, at.now)
	// The underlying player events have their own real progression tests. This fixture
	// starts the client with all five chests eligible and leaves the claims to Unity.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = service.Record(ctx, role.Role, liveops.TaskEvent{ID: "delivery-ui-task-ready", At: at.now(), Progress: []liveops.TaskProgress{
		{Metric: "login", Amount: 1}, {Metric: "afk_claim", Amount: 1}, {Metric: "normal_draws", Amount: 1},
		{Metric: "main_sweep", Amount: 5}, {Metric: "dungeon_clear", Amount: 4}, {Metric: "training_dungeon_clear", Amount: 1},
		{Metric: "arena_unranked_drill_completed", Amount: 3}, {Metric: "elite_clear", Amount: 1}, {Metric: "tower_challenge", Amount: 1},
		{Metric: "main_stages", Amount: 10}, {Metric: "chapters_cleared", Amount: 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	harness := deps.handler(t, liveops.NewTaskHandler(service))
	const listen = "127.0.0.1:18125"
	serveDeliveryUnityRealm(t, listen, base.base, harness.URL, at, "liveops.tasks.status", "liveops.tasks.claim", "liveops.redpoints.status")
	player.base = "http://" + listen
	const fixture = "unity-18125-tasks.json"
	initial := readPlayerTasks(t, player)
	for _, chest := range initial.DailyChests {
		if !chest.Complete || chest.Claimed {
			t.Fatalf("daily fixture should expose an unclaimed chest: %+v", chest)
		}
	}
	if initial.DailyPoints != 100 || initial.OpeningDay != 1 || len(initial.DailyChests) != 5 {
		t.Fatalf("unexpected task fixture: points=%d chests=%d opening day=%d", initial.DailyPoints, len(initial.DailyChests), initial.OpeningDay)
	}
	before := player.balances(t)
	exportDeliveryWindowsRole(t, fixture, player, credentials, role, nil)
	runDeliveryUnitySeason(t, player.base, fixture, "DailyChestsAndOpeningTaskUseFormalClaims", "batch2-tasks-daily-opening-formal.xml")
	player = reloginTutorialRole(t, player, credentials, role)
	first := readPlayerTasks(t, player)
	for _, chest := range first.DailyChests {
		if !chest.Claimed {
			t.Fatalf("Unity's daily claim did not persist: %s", chest.ID)
		}
	}
	if !deliveryOpeningView(t, first.OpeningTasks, "opening_1_1_1").Claimed ||
		player.balances(t)["gold"] != before["gold"]+500 {
		t.Fatal("Unity did not persist the personal goal and five daily gold payouts")
	}
	verifyDeliveryActivityGold(t, db, role.Role, 500, 15)
	beforeClose := player.balances(t)
	at.set(initial.OpeningEnd)
	runDeliveryUnitySeason(t, player.base, fixture, "OpeningWindowClosesButAchievementsStayClaimable", "batch2-tasks-expiry-achievement-formal.xml")
	player = reloginTutorialRole(t, player, credentials, role)
	final := readPlayerTasks(t, player)
	wallet := player.balances(t)
	if final.OpeningDay != 15 || !deliveryOpeningView(t, final.Achievements, "ach_campaign_1").Claimed ||
		deliveryOpeningView(t, final.OpeningTasks, "opening_1_1_2").Claimed ||
		wallet["normal_recruit_token"] != beforeClose["normal_recruit_token"]+2 || wallet["gold"] != beforeClose["gold"] {
		t.Fatal("the closed window changed the expired goal or failed to persist the independent achievement")
	}
	player.post("liveops.tasks.claim", liveops.TaskClaim{RequestID: "delivery-ui-task-expired", Scope: liveops.TaskOpeningGoal, Key: "opening_1_1_2"}).
		decode(t, http.StatusConflict, 48003, nil)
	t.Logf("one formal role claimed five daily chests and one open day-one goal, then restored the expired window and claimed an independent achievement")
}
