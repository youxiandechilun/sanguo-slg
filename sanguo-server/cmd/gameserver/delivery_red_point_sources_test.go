package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/arena"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealRedPointTreesAndSources(t *testing.T) {
	base, db := openDeliveryRedPointRealm(t)
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	player, login, card := createDeliveryRole(t, base, 1001, "dots")
	peer, _, peerCard := createDeliveryRole(t, base, 1001, "dotp")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6401, 6101, 6201, 6301, 6102, 6202})
	baseDots := readPlayerRedPoints(t, player)
	checkDeliveryRedPointLayout(t, baseDots)
	if steady := readPlayerRedPoints(t, player); !reflect.DeepEqual(baseDots, steady) {
		t.Fatal("unchanged red point reads changed the tree or version")
	}
	dungeons := readDeliveryDaily(t, player)
	dailyBefore := 0
	for _, row := range dungeons {
		if row.Unlocked {
			dailyBefore += row.Remaining
		}
	}
	if dailyBefore == 0 || playerPoint(baseDots, "dungeon_attempts") != dailyBefore {
		t.Fatalf("daily attempts count from red points=%d, list=%d", playerPoint(baseDots, "dungeon_attempts"), dailyBefore)
	}
	if playerPoint(baseDots, "codex_reward") != 0 {
		t.Fatal("the passive codex must not report a collectible reward")
	}

	assets, ids := openDeliverySpecialAssets(t, db)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, clock.Now)
	const ordinarySubject, rankedSubject = "红点普通邮件夹具", "红点排行邮件夹具"
	if err := mailbox.Enqueue(ctx, card.Role, "redpoint-mail-normal", ordinarySubject, []inventory.Delta{{Asset: inventory.Copper, Amount: 7}}); err != nil {
		t.Fatal(err)
	}
	if err := mailbox.EnqueueRanked(ctx, card.Role, "redpoint-mail-rank", rankedSubject, []inventory.Delta{{Asset: inventory.Gold, Amount: 11}}); err != nil {
		t.Fatal(err)
	}
	checkDeliveryHeroUpgradeRedPoint(t, peer)
	peerBefore := readPlayerRedPoints(t, peer)
	player.post("liveops.chat", liveops.ChatCommand{Action: "invite", RequestID: "redpoint-friend-invite", PeerID: peerCard.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	invited := readPlayerRedPoints(t, peer)
	requireDeliveryRedPointChange(t, peerBefore, invited, "friend_request", 1)
	peer.post("liveops.chat", liveops.ChatCommand{Action: "accept", RequestID: "redpoint-friend-accept", PeerID: card.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	requireDeliveryRedPointChange(t, invited, readPlayerRedPoints(t, peer), "friend_request", 0)
	t.Log("friend_request appeared for the target and cleared on official accept")

	beforeDaily := readPlayerRedPoints(t, player)
	checkDeliveryCampaignTaskDots(t, player, beforeDaily, dailyBefore)
	before := readPlayerRedPoints(t, player)
	if playerPoint(before, "pass_reward") != 0 {
		t.Fatal("pass tier became claimable before the last activity goal")
	}
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "tower", Action: "challenge", Stage: 1, RequestID: "redpoint-tower"})
	status := readPlayerTasks(t, player)
	if status.DailyPoints != 100 {
		t.Fatalf("actual tasks did not unlock the first pass tier: daily points %d", status.DailyPoints)
	}
	requireDeliveryRedPointChange(t, before, status.RedPoints, "pass_reward", 1)
	requireDeliveryRedPointChange(t, before, status.RedPoints, "daily_chests", 5)
	rewardDeliveryCommercial(t, player, liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "free", Tier: 1,
		RequestID: "redpoint-claim-pass"}, []inventory.Delta{{Asset: "normal_recruit_token", Amount: 2}})
	passClaimed := readPlayerRedPoints(t, player)
	requireDeliveryRedPointChange(t, status.RedPoints, passClaimed, "pass_reward", 0)
	claim := liveops.TaskClaim{RequestID: "redpoint-claim-chest", Scope: liveops.TaskDailyChest, Key: "20", Day: status.BusinessDay}
	player.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, nil)
	chestClaimed := readPlayerRedPoints(t, player)
	requireDeliveryRedPointChange(t, passClaimed, chestClaimed, "daily_chests", 4)
	player.post("liveops.tasks.claim", claim).decode(t, http.StatusOK, 0, nil)
	if replay := readPlayerRedPoints(t, player); !reflect.DeepEqual(chestClaimed, replay) {
		t.Fatal("same-number task claim bumped the badge version or leaf count")
	}
	t.Log("daily_chests and pass_reward appeared at 100 actual activity; both lowered immediately after their own claim and task replay stayed stable")

	mailDots := waitDeliveryMailRedPoints(t, player)
	mailPage := readPlayerMail(t, player, "")
	for _, sample := range []struct{ subject, key, other string }{
		{ordinarySubject, "mail_unread", "rank_mail"},
		{rankedSubject, "rank_mail", "mail_unread"},
	} {
		letter := findPlayerLetter(t, mailPage.Letters, sample.subject)
		player.post("mail.claim", struct {
			ID int64 `json:"mail_id,string"`
		}{letter.ID}).decode(t, http.StatusOK, 0, nil)
		claimed := readPlayerRedPoints(t, player)
		requireDeliveryRedPointChange(t, mailDots, claimed, sample.key, playerPoint(mailDots, sample.key)-1)
		if playerPoint(mailDots, sample.other) != playerPoint(claimed, sample.other) {
			t.Fatalf("claiming %s altered the other mail category badge", sample.subject)
		}
		mailDots = claimed
	}
	t.Log("ordinary and ranked messages written by an isolated mailbox fixture appeared after source recheck, then each official claim cleared only its own leaf")
	player = reloginTutorialRole(t, player, login, card)
	restored := readPlayerRedPoints(t, player)
	checkDeliveryRedPointLayout(t, restored)
	if !reflect.DeepEqual(mailDots, restored) {
		t.Fatal("password re-login and role selection changed the settled tree")
	}
	checkDeliveryRedPointClock(t, db, player, card.Role)
}

func TestRealLegionApplicationRedPoint(t *testing.T) {
	base, db := openDeliveryRedPointRealm(t)
	leader, _, leaderCard := createDeliveryRole(t, base, 1001, "dotgo")
	applicant, _, applicantCard := createDeliveryRole(t, base, 1001, "dotap")
	seedDeliveryDailyRole(t, db, leaderCard.Role, 25, 2, nil)
	before := readPlayerRedPoints(t, leader)
	var legion imperial.Legion
	doDeliveryLegionWrite(t, leader, imperial.Command{Action: "create", Name: "红点验" + strconv.FormatInt(leaderCard.RoleID, 36),
		RequestID: "redpoint-legion-create"}, &legion)
	if legion.ID <= 0 {
		t.Fatal("legion creation did not return an approval-mode legion")
	}
	var application struct {
		Legion int64 `json:"application"`
	}
	doDeliveryLegionWrite(t, applicant, imperial.Command{Action: "apply", Legion: legion.ID, RequestID: "redpoint-legion-apply"}, &application)
	if application.Legion != legion.ID {
		t.Fatalf("approval-mode application returned legion %d, want %d", application.Legion, legion.ID)
	}
	var list struct {
		Applications []imperial.LegionApplication `json:"applications"`
	}
	doDeliveryLegionWrite(t, leader, imperial.Command{Action: "applications"}, &list)
	if len(list.Applications) != 1 || list.Applications[0].RoleID != applicantCard.RoleID {
		t.Fatalf("actual application is missing from officer's public list: %+v", list)
	}
	pending := readPlayerRedPoints(t, leader)
	applicantPoints := readPlayerRedPoints(t, applicant)
	t.Logf("approval-mode legion %d via HTTP, applicant %d appeared in list, officer badge %d→%d, version %d→%d",
		legion.ID, applicantCard.RoleID, playerPoint(before, "legion_invite"), playerPoint(pending, "legion_invite"), before.Version, pending.Version)
	requireDeliveryRedPointChange(t, before, pending, "legion_invite", 1)
	var joined imperial.Legion
	doDeliveryLegionWrite(t, leader, imperial.Command{Action: "approve", Target: applicantCard.RoleID, RequestID: "redpoint-legion-approve"}, &joined)
	list.Applications = nil
	doDeliveryLegionWrite(t, leader, imperial.Command{Action: "applications"}, &list)
	done := readPlayerRedPoints(t, leader)
	if joined.ID != legion.ID || len(list.Applications) != 0 || playerPoint(applicantPoints, "legion_invite") != 0 {
		t.Fatal("approval did not remove the actionable row or leaked it to the applicant")
	}
	t.Logf("approval-mode legion %d via HTTP, applicant %d listed exactly once before approval, red point %d→%d→%d, officer version %d→%d→%d",
		legion.ID, applicantCard.RoleID, playerPoint(before, "legion_invite"), playerPoint(pending, "legion_invite"),
		playerPoint(done, "legion_invite"), before.Version, pending.Version, done.Version)
	requireDeliveryRedPointChange(t, pending, done, "legion_invite", 0)
}

func openDeliveryRedPointRealm(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	return openDeliveryIsolatedRealm(t, "SANGUO_TEST_REDPOINT_", "http://127.0.0.1:18123", "sanguo_delivery_redpoint_test")
}

func checkDeliveryRedPointLayout(t *testing.T, report liveops.RedPointStatus) {
	t.Helper()
	want := map[string][]string{
		"daily": {"dungeon_attempts", "daily_chests", "meal"}, "events": {"liveops_claim", "rank_mail", "pass_reward"},
		"growth": {"hero_upgrade", "codex_reward"}, "social": {"friend_request", "legion_invite", "mail_unread"},
	}
	if len(report.Groups) != len(want) {
		t.Fatalf("unexpected red point tree groups: %+v", report.Groups)
	}
	for _, group := range report.Groups {
		var leaves []string
		var total int
		for _, leaf := range group.Children {
			leaves = append(leaves, leaf.Key)
			if leaf.Count < 0 {
				t.Fatalf("negative red point: %+v", leaf)
			}
			total += leaf.Count
		}
		if !reflect.DeepEqual(want[group.ID], leaves) || total != group.Count {
			t.Fatalf("red point group %s expected keys %v and sum %d: %+v", group.ID, want[group.ID], total, group)
		}
		delete(want, group.ID)
	}
}

func requireDeliveryRedPointChange(t *testing.T, before, after liveops.RedPointStatus, key string, want int) {
	t.Helper()
	if after.Version <= before.Version || playerPoint(after, key) != want || playerPoint(before, key) == want {
		t.Fatalf("red point %s from %d→%d (want %d), version %d→%d", key,
			playerPoint(before, key), playerPoint(after, key), want, before.Version, after.Version)
	}
}

func checkDeliveryHeroUpgradeRedPoint(t *testing.T, actor deliveryRequestClient) {
	t.Helper()
	readDeliverySpecialPVE(t, actor, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "redpoint-hero-trial"})
	actor.post("recruit.draw", recruit.DrawRequest{RequestID: "redpoint-hero-draw", HallID: recruit.NormalHall,
		DrawCount: 1, PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
	saveTutorialFormation(t, actor, "redpoint-hero-formation", 1)
	locked := readPlayerRedPoints(t, actor)
	if playerPoint(locked, "hero_upgrade") != 0 {
		t.Fatal("Lv1 hero has no level available while the lord is Lv1")
	}
	clearTutorialCampaignStage(t, actor, 1, "")
	eligible := readPlayerRedPoints(t, actor)
	requireDeliveryRedPointChange(t, locked, eligible, "hero_upgrade", 1)
	lordLevel := readFullCampaignAccount(t, actor).Level
	upgradeTutorialHero(t, actor, 3401, 1, lordLevel, "")
	requireDeliveryRedPointChange(t, eligible, readPlayerRedPoints(t, actor), "hero_upgrade", 0)
	t.Log("hero_upgrade rose on lord XP cap change and cleared immediately after the funded hero upgrade")
}

func checkDeliveryCampaignTaskDots(t *testing.T, c deliveryRequestClient, initial liveops.RedPointStatus, dailyBefore int) {
	t.Helper()
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "redpoint-trial"})
	c.post("recruit.draw", recruit.DrawRequest{RequestID: "redpoint-first-draw", HallID: recruit.NormalHall,
		DrawCount: 1, PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
	drawn := readPlayerTasks(t, c)
	if playerPoint(drawn.RedPoints, "codex_reward") != 0 {
		t.Fatal("collecting a general must not report an unimplemented codex claim")
	}
	goal := deliveryOpeningView(t, drawn.OpeningTasks, "opening_1_3_1")
	if !goal.Complete || !goal.Open || goal.Claimed || playerPoint(drawn.RedPoints, "liveops_claim") <= playerPoint(initial, "liveops_claim") {
		t.Fatalf("draw did not create a claimable goal and its liveops point: %+v", goal)
	}
	c.post("liveops.tasks.claim", liveops.TaskClaim{RequestID: "redpoint-opening-claim", Scope: liveops.TaskOpeningGoal, Key: goal.ID}).
		decode(t, http.StatusOK, 0, nil)
	requireDeliveryRedPointChange(t, drawn.RedPoints, readPlayerRedPoints(t, c), "liveops_claim", playerPoint(drawn.RedPoints, "liveops_claim")-1)
	t.Log("liveops_claim rose on actual roster and opening-goal progress and lowered on official claim; passive codex had no claim badge")
	saveDeliveryFormation(t, c, "redpoint-pve", 6, 6401)
	for stage := 1; stage <= 10; stage++ {
		var reference string
		if stage == 8 {
			start := readTutorialAttempt(t, c, pve.Command{Mode: "campaign", Action: "start", Stage: stage, RequestID: "redpoint-loan"})
			reference = readTutorialAttempt(t, c, pve.Command{Mode: "campaign", Action: "ignite", Stage: stage,
				Reference: start.Reference, RequestID: "redpoint-ignite"}).Reference
		}
		clearTutorialCampaignStage(t, c, stage, reference)
	}
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "sweep", Stage: 1, Count: 3, RequestID: "redpoint-sweep"})
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "afk", Action: "quick", RequestID: "redpoint-afk"})
	daily := readPlayerRedPoints(t, c)
	for i, dungeon := range []string{"training", "treasury"} {
		for j, action := range []string{"challenge", "sweep"} {
			readDeliverySpecialPVE(t, c, pve.Command{Mode: "daily", Action: action, Key: dungeon,
				Difficulty: 1, RequestID: "redpoint-" + dungeon + "-" + action})
			spent := readPlayerRedPoints(t, c)
			requireDeliveryRedPointChange(t, daily, spent, "dungeon_attempts", dailyBefore-i*2-j-1)
			daily = spent
		}
	}
	t.Logf("the unlocked dungeon list matched %d attempts; four official plays each reduced the badge by one", dailyBefore)
	for i := range 3 {
		doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "practice", RequestID: fmt.Sprintf("redpoint-practice-%d", i)})
	}
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "elite", Action: "challenge", Stage: 1, RequestID: "redpoint-elite"})
}

func waitDeliveryMailRedPoints(t *testing.T, c deliveryRequestClient) liveops.RedPointStatus {
	t.Helper()
	deadline := time.Now().Add(18 * time.Second)
	for {
		status := readPlayerRedPoints(t, c)
		if playerPoint(status, "mail_unread") >= 1 && playerPoint(status, "rank_mail") >= 1 {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("mail source did not recheck before timeout: %+v", status)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func checkDeliveryRedPointClock(t *testing.T, db *sql.DB, player deliveryRequestClient, role model.Role) {
	t.Helper()
	assets, ids := openDeliverySpecialAssets(t, db)
	dir := filepath.Join("..", "..", "configs")
	taskRules, err := liveops.LoadTaskRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	accountRules, err := account.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	var seconds atomic.Int64
	tomorrow := clock.DayStart(clock.Now()).AddDate(0, 0, 1)
	noon := tomorrow.Add(12 * time.Hour)
	seconds.Store(noon.Add(-time.Second).Unix())
	now := func() time.Time { return time.Unix(seconds.Load(), 0).In(clock.Location()) }
	accounts := account.NewService(account.NewMySQLRepo(db), assets, nil, ids, now, accountRules)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, now)
	tasks := liveops.NewTaskService(taskRules, liveops.NewTaskMySQLRepo(db, ids), accounts, assets, mailbox, now)
	if err := tasks.RegisterRedPointSource("meal", 0, accounts.MealRedPoint); err != nil {
		t.Fatal(err)
	}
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
	account.NewHandler(accounts).Register(mux, auth)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	actor := player
	actor.base, actor.client = server.URL, server.Client()
	before := readPlayerRedPoints(t, actor)
	if playerPoint(before, "daily_chests") != 0 || playerPoint(before, "meal") != 0 {
		t.Fatalf("next day had pre-window/daily-clipped red points unexpectedly: %+v", before)
	}
	seconds.Store(noon.Unix())
	opened := readPlayerRedPoints(t, actor)
	requireDeliveryRedPointChange(t, before, opened, "meal", 1)
	actor.post("account.stamina.meal", struct {
		RequestID string `json:"request_id"`
		Meal      int    `json:"meal"`
	}{"redpoint-meal-window", 1}).decode(t, http.StatusOK, 0, nil)
	requireDeliveryRedPointChange(t, opened, readPlayerRedPoints(t, actor), "meal", 0)
	t.Log("controlled next-day window on the same MySQL actor reset chest count, opened the 12:00 meal leaf and cleared it through the authenticated meal claim")
}
