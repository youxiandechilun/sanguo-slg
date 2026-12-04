package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealOpeningTasksAndAchievements(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_OPENING_ACHIEVEMENT_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	player, login, card := createDeliveryRole(t, base, 1001, "opach")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401, 6101, 6201, 6301, 6102, 6202})
	assets, _ := openDeliverySpecialAssets(t, db)
	if err := assets.ApplyWithoutOverflow(ctx, card.Role, "delivery:opening-goal-assets", "delivery.fixture", []inventory.Delta{
		{Asset: inventory.Copper, Amount: 50_000_000}, {Asset: "expbook", Amount: 500_000},
		{Asset: "equip_stone", Amount: 2_000}, {Asset: "training_order", Amount: 20},
	}); err != nil {
		t.Fatal(err)
	}
	var created time.Time
	err := db.QueryRowContext(ctx, `SELECT created_at FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?`,
		card.ServerID, card.OriginServerID, card.RoleID).Scan(&created)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		OpeningWindow struct {
			EndDay int `json:"end_exclusive_day"`
		} `json:"opening_window"`
	}
	readFullCampaignConfig(t, "tasks_rewards.json", &cfg)
	if cfg.OpeningWindow.EndDay != 15 {
		t.Fatalf("the isolated task contract expects opening day 15 exclusive cutoff, got %d", cfg.OpeningWindow.EndDay)
	}
	initial := readPlayerTasks(t, player)
	if initial.OpeningDay != 1 || initial.OpeningCompleted != 0 || len(initial.OpeningTasks) != 100 || len(initial.Achievements) != 53 ||
		!initial.OpeningEnd.Equal(clock.DayStart(created).AddDate(0, 0, cfg.OpeningWindow.EndDay-1)) {
		t.Fatalf("fresh personal opening state day=%d completed=%d goals=%d achievements=%d end=%s created=%s",
			initial.OpeningDay, initial.OpeningCompleted, len(initial.OpeningTasks), len(initial.Achievements), initial.OpeningEnd, created)
	}
	t.Logf("fixture only: role=%d lord Lv190/six generals and resources seeded, actual opening days anchored to account creation; 100 opening goals, 53 achievements and exclusive end %s", card.RoleID, initial.OpeningEnd)
	denyDeliveryOpeningClaim(t, player, player, liveops.TaskOpeningGoal, "opening_1_1_1", "opening-before-stage")
	denyDeliveryOpeningClaim(t, player, player, liveops.TaskAchievement, "ach_campaign_1", "achievement-before-stage")
	denyDeliveryOpeningClaim(t, player, player, liveops.TaskOpeningMilestone, "15", "opening-before-milestone")

	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "opening-skip-trial"})
	player.post("recruit.draw", recruit.DrawRequest{RequestID: "opening-free-first", HallID: recruit.NormalHall,
		TutorialTrigger: recruit.FirstSingle, PaymentMethod: recruit.PayFree, DrawCount: 1}).decode(t, http.StatusOK, 0, nil)
	player.post("recruit.draw", recruit.DrawRequest{RequestID: "opening-copper-ten", HallID: recruit.NormalHall,
		PaymentMethod: recruit.PayCopper, DrawCount: 10}).decode(t, http.StatusOK, 0, nil)
	upgradeTutorialHero(t, player, 3401, 1, 17, "")
	upgradeTutorialHero(t, player, 3401, 7, 8, "weapon")
	var lord growth.GrowthStatus
	player.post("growth.status", struct{}{}).decode(t, http.StatusOK, 0, &lord)
	player.post("growth.apply", growth.OperationRequest{RequestID: "opening-day-two-spear", ModuleID: 13, Action: "upgrade",
		ExpectedVersion: lord.Version, Key: "spear", TargetRank: 2}).decode(t, http.StatusOK, 0, nil)
	saveDeliveryFormation(t, player, "opening-pve", 6, 6401)

	var campaign deliveryFullCampaignRules
	readFullCampaignConfig(t, "pve_dungeons.json", &campaign)
	var firstClaim liveops.TaskClaim
	var firstReceipt liveops.TaskClaimResult
	for stage := 1; stage <= 5*campaign.Main.StagesChapter; stage++ {
		var ref string
		if stage == campaign.Main.Tutorial.Stage {
			start := readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "start", Stage: stage, RequestID: "opening-loan"})
			ref = readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "ignite", Stage: stage,
				RequestID: "opening-ignite", Reference: start.Reference}).Reference
			if ref == "" {
				t.Fatal("expected the official tutorial battle reference")
			}
		}
		clearTutorialCampaignStage(t, player, stage, ref)
		if stage == campaign.Main.StagesChapter {
			status := readPlayerTasks(t, player)
			first := deliveryOpeningView(t, status.Achievements, "ach_campaign_1")
			second := deliveryOpeningView(t, status.Achievements, "ach_campaign_2")
			if first.Progress != 1 || !first.Complete || second.Progress != 1 || second.Complete {
				t.Fatalf("the first chapter did not open only the first campaign achievement: %+v %+v", first, second)
			}
			denyDeliveryOpeningClaim(t, player, player, liveops.TaskAchievement, second.ID, "achievement-before-fifth-chapter")
			firstClaim, firstReceipt = claimDeliveryOpeningTask(t, db, player, player, card.Role, liveops.TaskAchievement, first, 0, "achievement-first-chapter")
		}
	}
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "afk", Action: "quick", RequestID: "opening-free-afk"})
	progress := readPlayerTasks(t, player)
	advanced := deliveryOpeningView(t, progress.Achievements, "ach_campaign_2")
	if advanced.Progress != 5 || !advanced.Complete || advanced.Claimed {
		t.Fatalf("five real cleared chapters did not reach the second achievement: %+v", advanced)
	}
	// Keep one completed day-one goal unclaimed so the expiry result can be distinguished from milestone mail.
	const heldGoal = "opening_1_1_3"
	for _, task := range progress.OpeningTasks {
		if task.OpensDay != 1 || !task.Complete || task.ID == heldGoal {
			continue
		}
		claimDeliveryOpeningTask(t, db, player, player, card.Role, liveops.TaskOpeningGoal, task, initial.BusinessDay, "opening-first-"+task.ID)
	}
	beforeLogin := readPlayerTasks(t, player)
	availableSecond := deliveryOpeningView(t, beforeLogin.OpeningTasks, "opening_2_1_1")
	if beforeLogin.OpeningCompleted != 12 || availableSecond.Open || !availableSecond.Complete || availableSecond.Progress != 8 {
		t.Fatalf("day-one objectives or locked progress are inconsistent: claimed=%d next-up=%+v", beforeLogin.OpeningCompleted, availableSecond)
	}
	denyDeliveryOpeningClaim(t, player, player, liveops.TaskOpeningGoal, availableSecond.ID, "opening-day-two-too-early")
	beforeRelogin := player.balances(t)
	player = reloginTutorialRole(t, player, login, card)
	var reopened liveops.TaskClaimResult
	player.post("liveops.tasks.claim", firstClaim).decode(t, http.StatusOK, 0, &reopened)
	afterLogin := readPlayerTasks(t, player)
	if !maps.Equal(beforeRelogin, player.balances(t)) || !reflect.DeepEqual(firstReceipt, reopened) ||
		!reflect.DeepEqual(beforeLogin.OpeningTasks, afterLogin.OpeningTasks) || !reflect.DeepEqual(beforeLogin.Achievements, afterLogin.Achievements) {
		t.Fatal("real password login and role selection did not retain opening progress, achievement eligibility and receipts")
	}
	t.Logf("finished 50 real campaign stages, achieved cumulative chapter milestones 1 and 5, verified %d day-one goal payouts and restored progression after password login", beforeLogin.OpeningCompleted)
	checkDeliveryOpeningClock(t, db, player, card.Role, created, initial, firstClaim, firstReceipt, heldGoal)
}

func deliveryOpeningView(t *testing.T, views []liveops.TaskView, id string) liveops.TaskView {
	t.Helper()
	for _, view := range views {
		if view.ID == id {
			return view
		}
	}
	t.Fatalf("missing task view %q", id)
	return liveops.TaskView{}
}

func denyDeliveryOpeningClaim(t *testing.T, tasks, wallet deliveryRequestClient, scope, key, requestID string) {
	t.Helper()
	assets := wallet.balances(t)
	tasks.post("liveops.tasks.claim", liveops.TaskClaim{RequestID: requestID, Scope: scope, Key: key}).
		decode(t, http.StatusConflict, 48003, nil)
	if !maps.Equal(assets, wallet.balances(t)) {
		t.Fatalf("locked objective %s changed wallet", key)
	}
}

func claimDeliveryOpeningTask(t *testing.T, db *sql.DB, tasks, wallet deliveryRequestClient, role model.Role,
	scope string, task liveops.TaskView, period int, key string) (liveops.TaskClaim, liveops.TaskClaimResult) {
	t.Helper()
	if !task.Open || !task.Complete || task.Claimed || len(task.Grants) == 0 {
		t.Fatalf("unexpected claimable task state: %+v", task)
	}
	claim := liveops.TaskClaim{RequestID: key, Scope: scope, Key: task.ID}
	before := wallet.balances(t)
	var first, replay, duplicate liveops.TaskClaimResult
	tasks.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &first)
	tasks.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, &replay)
	other := claim
	other.RequestID += "-another"
	tasks.post("liveops.tasks.claim", other).decode(t, http.StatusOK, 0, &duplicate)
	changed := claim
	changed.Key = task.ID + "-different"
	tasks.post("liveops.tasks.claim", changed).decode(t, http.StatusConflict, 48004, nil)
	if first.Already || first.Scope != scope || first.Key != task.ID || !slices.Equal(first.Claims, []string{task.ID}) ||
		!slices.Equal(first.Grants, task.Grants) || !reflect.DeepEqual(first, replay) || !duplicate.Already || len(duplicate.Grants) != 0 {
		t.Fatalf("opening/achievement %s claim and replays differ from catalog: first=%+v replay=%+v duplicate=%+v", task.ID, first, replay, duplicate)
	}
	for _, grant := range task.Grants {
		before[grant.Asset] += grant.Amount
	}
	if !maps.Equal(before, wallet.balances(t)) {
		t.Fatalf("%s has unintended or repeated wallet movement", task.ID)
	}
	identity := sha256.Sum256([]byte(scope + "\x00" + task.ID + "\x00" + strconv.Itoa(period)))
	checkDeliverySpecialLedger(t, db, role, "tasks:"+base64.RawURLEncoding.EncodeToString(identity[:]), task.Grants)
	t.Logf("%s %s paid %v once, same key replay matched, new key paid zero and changed payload returned 48004", scope, task.ID, task.Grants)
	return claim, first
}

func checkDeliveryOpeningClock(t *testing.T, db *sql.DB, player deliveryRequestClient, role model.Role, created time.Time,
	initial liveops.TasksStatus, firstClaim liveops.TaskClaim, firstReceipt liveops.TaskClaimResult, heldGoal string) {
	t.Helper()
	assets, ids := openDeliverySpecialAssets(t, db)
	dir := filepath.Join("..", "..", "configs")
	rules, err := liveops.LoadTaskRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	accountRules, err := account.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	mailRules, err := mail.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	var seconds atomic.Int64
	seconds.Store(clock.DayStart(created).AddDate(0, 0, 1).Add(8 * time.Hour).Unix())
	now := func() time.Time { return time.Unix(seconds.Load(), 0).In(clock.Location()) }
	accounts := account.NewService(account.NewMySQLRepo(db), assets, nil, ids, now, accountRules)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, now).WithRules(mailRules)
	tasks := liveops.NewTaskService(rules, liveops.NewTaskMySQLRepo(db, ids), accounts, assets, mailbox, now)
	mux := http.NewServeMux()
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if token, ok := gamehttp.Bearer(r.Header.Get("Authorization")); ok && token == player.token {
				r = r.WithContext(gamehttp.WithRole(r.Context(), role))
			}
			next(w, r)
		}
	}
	liveops.NewTaskHandler(tasks).Register(mux, auth)
	mail.NewHandler(mailbox).Register(mux, auth)
	clocked := httptest.NewServer(mux)
	t.Cleanup(clocked.Close)
	c := player
	c.base, c.client = clocked.URL, clocked.Client()

	secondDay := readPlayerTasks(t, c)
	if secondDay.OpeningDay != 2 || secondDay.OpeningCompleted != 12 || !secondDay.OpeningEnd.Equal(initial.OpeningEnd) {
		t.Fatalf("personal opening progress did not survive the business-day change: day=%d completed=%d end=%s", secondDay.OpeningDay, secondDay.OpeningCompleted, secondDay.OpeningEnd)
	}
	for _, goal := range []string{"opening_2_1_1", "opening_2_2_1"} {
		claimDeliveryOpeningTask(t, db, c, player, role, liveops.TaskOpeningGoal,
			deliveryOpeningView(t, secondDay.OpeningTasks, goal), initial.BusinessDay, "opening-second-"+goal)
	}
	// The day-one enhancement also qualifies for the higher day-two goal.
	third := deliveryOpeningView(t, secondDay.OpeningTasks, "opening_2_1_2")
	claimDeliveryOpeningTask(t, db, c, player, role, liveops.TaskOpeningGoal, third, initial.BusinessDay, "opening-second-"+third.ID)
	seconds.Store(initial.OpeningEnd.Add(-time.Second).Unix())
	old := readPlayerTasks(t, c)
	milestone := deliveryOpeningView(t, old.OpeningMilestones, "15")
	if old.OpeningDay != 14 || old.OpeningCompleted != 15 || !milestone.Open || !milestone.Complete || milestone.Claimed {
		t.Fatalf("expected an earned, unclaimed 15-goal milestone one second before expiry: day=%d counted=%d milestone=%+v",
			old.OpeningDay, old.OpeningCompleted, milestone)
	}
	beforeExpiry := player.balances(t)
	seconds.Store(initial.OpeningEnd.Unix())
	closed := readPlayerTasks(t, c)
	late := deliveryOpeningView(t, closed.OpeningMilestones, "15")
	goal := deliveryOpeningView(t, closed.OpeningTasks, heldGoal)
	if closed.OpeningDay != 15 || late.Open || !late.Claimed || !goal.Complete || goal.Open || goal.Claimed ||
		!maps.Equal(beforeExpiry, player.balances(t)) {
		t.Fatalf("wrong cutoff transition: day=%d milestone=%+v held=%+v", closed.OpeningDay, late, goal)
	}
	denyDeliveryOpeningClaim(t, c, player, liveops.TaskOpeningGoal, heldGoal, "opening-expired-individual")
	var replay liveops.TaskClaimResult
	c.post("liveops.tasks.claim", firstClaim).decode(t, http.StatusOK, 0, &replay)
	if !reflect.DeepEqual(firstReceipt, replay) || !maps.Equal(beforeExpiry, player.balances(t)) {
		t.Fatal("prior achievement receipt changed or minted assets when replayed after opening expiry")
	}
	second := deliveryOpeningView(t, closed.Achievements, "ach_campaign_2")
	if second.Progress != 5 {
		t.Fatalf("lifetime chapter progress lost across opening expiry: %+v", second)
	}
	claimDeliveryOpeningTask(t, db, c, player, role, liveops.TaskAchievement, second, 0, "achievement-fifth-chapter-after-expiry")
	readPlayerTasks(t, c)
	var messages mail.Page
	c.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &messages)
	var milestoneID int64
	for _, letter := range messages.Letters {
		if letter.Subject != "开服狂欢里程碑补发" {
			continue
		}
		if milestoneID != 0 || letter.ClaimedAt != nil || !slices.Equal(letter.Grants, milestone.Grants) {
			t.Fatalf("unexpected or duplicate milestone mail: %+v", letter)
		}
		milestoneID = letter.ID
	}
	if milestoneID <= 0 {
		t.Fatal("no late claim mail at exclusive opening-window cutoff")
	}
	before := player.balances(t)
	input := struct {
		ID int64 `json:"mail_id,string"`
	}{milestoneID}
	var claimed, repeated mail.Letter
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &claimed)
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &repeated)
	for _, grant := range milestone.Grants {
		before[grant.Asset] += grant.Amount
	}
	if claimed.ID != milestoneID || claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, repeated) || !maps.Equal(before, player.balances(t)) {
		t.Fatal("claim or replay of the late milestone mail changed the expected single payout")
	}
	checkDeliverySpecialLedger(t, db, role, "mail:"+strconv.FormatInt(milestoneID, 10), milestone.Grants)
	t.Logf("controlled clock on real MySQL role: day 2 restored pre-unlock progress and reached 15 claimed goals; day 15 closed individual goals, preserved achievements and delivered one late milestone mail %d with %+v", milestoneID, milestone.Grants)
}
