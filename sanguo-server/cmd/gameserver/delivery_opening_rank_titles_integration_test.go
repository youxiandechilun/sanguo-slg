package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const openingRankMail = "充值风云榜结算奖励"

type rankTitleMailFault struct {
	*mail.Service
	failure error
}

func (m *rankTitleMailFault) EnqueueRanked(ctx context.Context, role model.Role, key, subject string, grants []inventory.Delta) error {
	if err := m.Service.EnqueueRanked(ctx, role, key, subject, grants); err != nil {
		return err
	}
	if m.failure != nil && subject == openingRankMail {
		err := m.failure
		m.failure = nil
		return err
	}
	return nil
}

func TestRealOpeningRankTitleAwardsAndAttributes(t *testing.T) {
	t.Run("runner_below_threshold_after_refund", func(t *testing.T) { runOpeningRankTitleAwards(t, false) })
	t.Run("runner_meets_threshold_after_refund", func(t *testing.T) { runOpeningRankTitleAwards(t, true) })
}

func runOpeningRankTitleAwards(t *testing.T, runnerQualifies bool) {
	t.Helper()
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_RANK_TITLES_", "http://127.0.0.1:18093", "sanguo_delivery_rank_title_test")
	deps := newDeliverySeasonDependencies(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	now := clock.Now().Truncate(time.Second)
	realm := openDeliveryRechargeFixtureRealm(t, ctx, db, now)
	at := &deliverySeasonClock{}
	at.set(now)
	rules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruitRules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	roster := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	legacy := growth.NewMySQLRepo(db)
	mailbox := &rankTitleMailFault{Service: deps.mailbox}
	commercial := liveops.NewCommercial(rules, liveops.NewCommercialRepo(db, deps.ids), deps.accounts,
		deps.assets, roster, mailbox, []byte(strings.Repeat("b", 32)), at.now)
	wireOpeningRankTitles(commercial, db, deps.teams)
	harness := deps.handler(t, commercial)
	fixture := deliveryRequestClient{base: harness.URL, client: base.client}

	players := make([]deliverySeasonRole, 3)
	allOrders := make([][]liveops.PaymentNotice, len(players))
	runnerOrders, runnerMails := 5, 0
	var runnerTitles []string
	if runnerQualifies {
		runnerOrders, runnerMails = 6, 1
		runnerTitles = []string{"launch_warlord"}
	}
	for i, count := range []int{7, runnerOrders, 3} {
		c, login, card := createDeliveryRole(t, base, realm, "rtitle")
		players[i] = deliverySeasonRole{c, login, card}
		readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "rank-title-skip"})
		c.post("recruit.draw", recruit.DrawRequest{RequestID: "rank-title-starter", HallID: recruit.NormalHall, DrawCount: 1,
			PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
		saveDeliveryFormation(t, c, "rank-title-formation", 1, 3401)
		for order := range count {
			notice := newDeliveryPaymentNotice(card.Role, fmt.Sprintf("title-%d-%d", card.RoleID, order+1), "jade_648", 64800)
			notice.PaidAt, notice.IssuedAt = at.now(), at.now()
			sendDeliveryPaymentNotice(t, fixture, notice).decode(t, http.StatusOK, 0, nil)
			allOrders[i] = append(allOrders[i], notice)
		}
	}
	winner, runner, third := players[0], players[1], players[2]
	if err := legacy.GrantProfileTitles(ctx, winner.card.Role, []string{"launch_general"}, deps.teams); err != nil {
		t.Fatal(err)
	}
	start := clock.DayStart(now)
	end, ready := start.AddDate(0, 0, 7), start.AddDate(0, 0, 8)
	period := "open_server_recharge_rank:" + start.Format("20060102")
	at.set(end.Add(time.Hour))
	late := newDeliveryPaymentNotice(winner.card.Role, fmt.Sprintf("title-late-%d", winner.card.RoleID), "jade_648", 64800)
	late.PaidAt, late.IssuedAt = end.Add(-time.Minute), at.now()
	sendDeliveryPaymentNotice(t, fixture, late).decode(t, http.StatusOK, 0, nil)
	refundDeliveryOpeningTitlePayment(t, fixture, allOrders[1][0], at.now())
	verifyDeliveryRechargeScore(t, winner.use(harness), winner.card.Role, 51840)
	runnerScore := int64(runnerOrders-1) * 6480
	verifyDeliveryRechargeScore(t, runner.use(harness), runner.card.Role, runnerScore)
	verifyDeliveryRechargeScore(t, third.use(harness), third.card.Role, 19440)

	at.set(ready.Add(-time.Second))
	if err := commercial.Tick(ctx, realm, at.now()); err != nil {
		t.Fatal(err)
	}
	assertDeliveryRechargeNotSettled(t, ctx, db, realm, period)
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general"})
	checkOpeningTitleRecord(t, ctx, legacy, runner, nil)
	checkOpeningTitleRecord(t, ctx, legacy, third, nil)
	baseline := captureOpeningTitleStats(t, ctx, deps.teams, winner.card.Role)
	runnerBaseline := captureOpeningTitleStats(t, ctx, deps.teams, runner.card.Role)
	thirdBaseline := captureOpeningTitleStats(t, ctx, deps.teams, third.card.Role)
	t.Logf("before Shanghai grace closed: signed late order raised first to 51840; repeated confirmed refund cut second to %d (minimum 30000); third 19440; no new title awarded", runnerScore)

	at.set(ready)
	failure := errors.New("isolated exception after actual opening rank mail write")
	mailbox.failure = failure
	if err := commercial.Tick(ctx, realm, at.now()); !errors.Is(err, failure) {
		t.Fatalf("expected forced transaction rollback after title and mail writes: %v", err)
	}
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general"})
	if rolledBack := captureOpeningTitleStats(t, ctx, deps.teams, winner.card.Role); rolledBack != baseline {
		t.Fatalf("title and formation revision escaped the failed payout: before=%+v after=%+v", baseline, rolledBack)
	}
	if countOpeningRankMail(t, db, winner.card.Role) != 0 {
		t.Fatal("opening rank mail escaped the failed payout")
	}

	if err := commercial.Tick(ctx, realm, at.now()); err != nil {
		t.Fatal(err)
	}
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general", "launch_emperor"})
	checkOpeningTitleRecord(t, ctx, legacy, runner, runnerTitles)
	checkOpeningTitleRecord(t, ctx, legacy, third, []string{"launch_general"})
	for player, expected := range map[model.Role]int{winner.card.Role: 1, runner.card.Role: runnerMails, third.card.Role: 1} {
		if countOpeningRankMail(t, db, player) != expected {
			t.Fatalf("role %d did not receive %d original rank deliveries", player.RoleID, expected)
		}
	}
	after := captureOpeningTitleStats(t, ctx, deps.teams, winner.card.Role)
	runnerAfter := captureOpeningTitleStats(t, ctx, deps.teams, runner.card.Role)
	thirdAfter := captureOpeningTitleStats(t, ctx, deps.teams, third.card.Role)
	checkOpeningTitleStatIncrease(t, baseline, after, 1.10/1.04)
	checkOpeningTitleStatIncrease(t, thirdBaseline, thirdAfter, 1.04)
	if runnerQualifies {
		checkOpeningTitleStatIncrease(t, runnerBaseline, runnerAfter, 1.06)
		t.Logf("qualifying runner-up: ATK %.6f→%.6f, HP %.6f→%.6f, ratio 1.06 and a new battle revision",
			runnerBaseline.attack, runnerAfter.attack, runnerBaseline.health, runnerAfter.health)
	} else if runnerAfter != runnerBaseline {
		t.Fatal("runner-up who fell below the refund-adjusted threshold gained battle attributes")
	}
	t.Logf("settlement and rollback test: champion strongest tier ATK %.6f→%.6f, HP %.6f→%.6f, ratio 1.10/1.04; third ATK %.6f→%.6f HP %.6f→%.6f, ratio 1.04; new battle revision for both",
		baseline.attack, after.attack, baseline.health, after.health, thirdBaseline.attack, thirdAfter.attack, thirdBaseline.health, thirdAfter.health)
	// Newly earned attributes activate at official delivery, independently of inbox claim/appearance.
	winner.route = reloginTutorialRole(t, winner.route, winner.login, winner.card)
	view := readDeliveryAppearance(t, winner.route)
	expectAppearanceOption(t, view.Titles, "launch_emperor", true)
	if view.TitleID != "" || winner.route.balances(t)["launch_emperor"] != 0 {
		t.Fatal("opening rank title should be earned while its visual selection and unclaimed inventory remain independent")
	}
	lower := "launch_general"
	request := deliveryAppearanceRequest{"rank-display-lower-title", account.AppearanceUpdate{TitleID: &lower}}
	winner.route.post(appearanceSetRoute, request).decode(t, http.StatusOK, 0, nil)
	if painted := captureOpeningTitleStats(t, ctx, deps.teams, winner.card.Role); painted != after {
		t.Fatal("displaying a lower earned title changed the highest-tier battle attributes")
	}
	claimDeliveryImperialMail(t, winner.route, openingRankMail, mail.CategoryRankReward, []inventory.Delta{
		{Asset: "exclusive_weapon_6401", Amount: 1}, {Asset: "launch_gold_choice", Amount: 1}, {Asset: "launch_emperor", Amount: 1},
	})
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general", "launch_emperor"})
	at.set(ready.Add(time.Minute))
	refundDeliveryOpeningTitlePayment(t, fixture, late, at.now())
	verifyDeliveryRechargeScore(t, winner.use(harness), winner.card.Role, 51840)
	var pointsDebt int64
	err = db.QueryRowContext(ctx, `SELECT JSON_UNQUOTE(JSON_EXTRACT(state_json,'$.PointDebt'))
		FROM commercial_profiles WHERE origin_server_id=? AND role_id=?`, winner.card.OriginServerID, winner.card.RoleID).Scan(&pointsDebt)
	if err != nil || pointsDebt != 6480 {
		t.Fatalf("post-freeze refund debt=%d, expected 6480: %v", pointsDebt, err)
	}
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general", "launch_emperor"})
	t.Log("post-settlement refund retained the frozen score and permanent title; the original 6480 points became one debt, and the rank mail claimed once")

	// Emulate two roles whose rank awards predate the growth writer. Keep the official
	// mail as the positive evidence, withhold its visibility for the missing-evidence case.
	for _, player := range []deliverySeasonRole{winner, third} {
		raw := "[]"
		if player.card.Role == winner.card.Role {
			raw = "[\"launch_general\"]"
		}
		result, err := db.ExecContext(ctx, `UPDATE players SET global_growth=JSON_SET(global_growth,'$.titles',CAST(? AS JSON))
			WHERE server_id=? AND origin_server_id=? AND player_id=?`, raw, player.card.ServerID, player.card.OriginServerID, player.card.RoleID)
		checkFixtureRows(t, result, err, 1)
	}
	history := mail.NewMySQLRepo(db)
	commercial.WithOpeningRankTitles(func(ctx context.Context, role model.Role, ids []string) error {
		return legacy.GrantProfileTitles(ctx, role, ids, deps.teams)
	}, func(ctx context.Context, role model.Role, key string) ([]inventory.Delta, bool, error) {
		if role.OriginServerID == third.card.OriginServerID && role.RoleID == third.card.RoleID {
			return nil, false, nil
		}
		return history.RankedReward(ctx, role, key)
	})
	for range 2 {
		if err := commercial.Tick(ctx, realm, at.now()); err != nil {
			t.Fatal(err)
		}
	}
	checkOpeningTitleRecord(t, ctx, legacy, winner, []string{"launch_general", "launch_emperor"})
	checkOpeningTitleRecord(t, ctx, legacy, third, nil)
	if countOpeningRankMail(t, db, winner.card.Role) != 1 || countOpeningRankMail(t, db, third.card.Role) != 1 ||
		winner.route.balances(t)["launch_emperor"] != 1 {
		t.Fatal("historical title repair reissued rewards")
	}
	t.Logf("historical reconciliation: role %d repaired from original rank mail without another payout; missing evidence for role %d was logged and did not unlock a title",
		winner.card.RoleID, third.card.RoleID)
}

func refundDeliveryOpeningTitlePayment(t *testing.T, h deliveryRequestClient, notice liveops.PaymentNotice, now time.Time) {
	t.Helper()
	notice.Event, notice.IssuedAt = "refunded", now
	notice.RefundAt = &notice.IssuedAt
	sendDeliveryPaymentNotice(t, h, notice).decode(t, http.StatusOK, 0, nil)
	sendDeliveryPaymentNotice(t, h, notice).decode(t, http.StatusOK, 0, nil)
}

func checkOpeningTitleRecord(t *testing.T, ctx context.Context, growthRepo *growth.MySQLRepo, player deliverySeasonRole, want []string) {
	t.Helper()
	_, _, titles, err := growthRepo.ReadProfileTitles(ctx, player.card.Role)
	if err != nil || !slices.Equal(titles, want) {
		t.Fatalf("role %d stored earned titles %v, expected %v: %v", player.card.RoleID, titles, want, err)
	}
}

func countOpeningRankMail(t *testing.T, db *sql.DB, role model.Role) int {
	t.Helper()
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM game_mail WHERE origin_server_id=? AND role_id=? AND ranked=TRUE AND subject=?`,
		role.OriginServerID, role.RoleID, openingRankMail).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	return count
}

type openingTitleStats struct {
	revision       int64
	attack, health float64
}

func captureOpeningTitleStats(t *testing.T, ctx context.Context, teams *formation.Service, role model.Role) openingTitleStats {
	t.Helper()
	combat, err := teams.Capture(ctx, role, formation.PVE)
	if err != nil {
		t.Fatal(err)
	}
	if len(combat.Squads) != 1 || len(combat.Squads[0].Units) != 1 || combat.Squads[0].Units[0].GeneralID != 3401 {
		t.Fatal("title panel probe did not use the original deployed general")
	}
	stats := combat.Squads[0].Units[0].Stats
	return openingTitleStats{combat.Source.GrowthRevision, stats[battle.StatATK], stats[battle.StatHP]}
}

func checkOpeningTitleStatIncrease(t *testing.T, before, after openingTitleStats, ratio float64) {
	t.Helper()
	// Both independent snapshots round the final panel to integers.
	tolerance := (1 + ratio) / 2
	if math.Abs(after.attack-before.attack*ratio) > tolerance || math.Abs(after.health-before.health*ratio) > tolerance || after.revision == before.revision {
		t.Fatalf("title yielded unexpected multiplier: attack %.8f→%.8f, health %.8f→%.8f, expected ratio=%.8f, revision=%d→%d",
			before.attack, after.attack, before.health, after.health, ratio, before.revision, after.revision)
	}
}
