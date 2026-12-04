package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
)

type deliveryImperialRegistration struct {
	Legion int64
	Roster []model.Role
}

type deliveryImperialTeam struct {
	At, Equipment, Moving string
	RespawnAt             int64
	EquipRank             int
}

type deliveryImperialRoom struct {
	Phase     string
	Index     int
	StartRank int
	Members   []int64
	Camp      map[int64]string
	Teams     map[int64]deliveryImperialTeam
	Gates     map[string]int64
	Scores    map[int64]struct {
		Points      int64
		GateDamage  int64
		HallSeconds int64
	}
	Contributions map[int64]struct{ Points int64 }
	Nodes         map[string]struct{ Legion int64 }
}

type deliveryImperialLot struct {
	ID    string
	Buyer model.Role
	Price int64
	Done  bool
}

type deliveryImperialEvent struct {
	Week      int                     `json:"week"`
	Room      *deliveryImperialRoom   `json:"room"`
	FinalRoom *imperial.FinalRoomView `json:"final_room"`
	Ranking   []int64                 `json:"ranking"`
	Regent    int64                   `json:"regent,string"`
	Auction   *struct {
		Lots     []deliveryImperialLot
		Eligible []struct{ Role model.Role }
	} `json:"auction"`
}

type deliveryImperialClockRepo struct {
	*imperial.MySQLRepo
	reportFailure error
}

func (r deliveryImperialClockRepo) Get(ctx context.Context, server, scope int64, key string) ([]byte, error) {
	// A simulated future event must not change leadership or maintenance dates of other clubs.
	if scope == 0 && key == "maintenance" {
		return []byte("9223372036854775807"), nil
	}
	return r.MySQLRepo.Get(ctx, server, scope, key)
}

func (r *deliveryImperialClockRepo) SaveBattleReport(ctx context.Context, key string, report imperial.BattleReport) error {
	if err := r.MySQLRepo.SaveBattleReport(ctx, key, report); err != nil {
		return err
	}
	err := r.reportFailure
	r.reportFailure = nil
	return err
}

func TestRealBatch4ImperialRankedFinalAndAuction(t *testing.T) {
	runDeliveryImperialRankedFinalAndAuction(t, nil)
}

func runDeliveryImperialRankedFinalAndAuction(t *testing.T, afterAwards func(*sql.DB, deliverySeasonRole, deliverySeasonRole),
	finalScenario ...func(deliverySeasonRole, string, *deliverySeasonClock, time.Time, func(time.Time))) {
	t.Helper()
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliveryImperialRankedFinalInRealm(t, base, db, afterAwards, finalScenario...)
}

func runDeliveryImperialRankedFinalInRealm(t *testing.T, base deliveryRequestClient, db *sql.DB,
	afterAwards func(*sql.DB, deliverySeasonRole, deliverySeasonRole),
	finalScenario ...func(deliverySeasonRole, string, *deliverySeasonClock, time.Time, func(time.Time))) {
	t.Helper()
	deps := newDeliverySeasonDependencies(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	rules, err := imperial.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	monday := chooseDeliverySeasonWeek(t, func(at time.Time) (bool, error) {
		var count int
		err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM imperial_state WHERE server_id=1001 AND scope_id=0 AND state_key=?", "war:"+at.Format("20060102")).Scan(&count)
		return count != 0, err
	})
	days := func(day, hour, minute int) time.Time {
		return monday.AddDate(0, 0, day).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	at := &deliverySeasonClock{}
	repo := &deliveryImperialClockRepo{MySQLRepo: imperial.NewMySQLRepo(db, deps.ids)}
	mode := imperial.NewService(rules, repo, deps.teams, deps.accounts, deps.assets, deps.mailbox, deps.ids, func() (string, *battle.RuleSet) {
		published := deps.catalog.Battle()
		return published.Version, published.Rules
	}, at.now).WithReportWindow(7*24*time.Hour, 50)
	worldProbe := os.Getenv("SANGUO_TEST_BI_IMPERIAL") == "1"
	if worldProbe {
		world, err := operations.NewWorldAnalytics(db, deps.configDir)
		if err != nil {
			t.Fatal(err)
		}
		mode.WithWorldAnalytics(world)
	}
	harness := deps.handler(t, imperial.NewHandler(mode))
	tick := func(when time.Time) {
		t.Helper()
		at.set(when)
		if err := mode.Tick(ctx, 1001, when); err != nil {
			t.Fatalf("imperial tick at %s: %v", when, err)
		}
	}
	var clubs [2]imperial.Legion
	var roles [2][5]deliverySeasonRole
	for group := range roles {
		for member := range roles[group] {
			c, login, card := createDeliveryRole(t, base, 1001, "imprun")
			roles[group][member] = deliverySeasonRole{c, login, card}
			roster := []int{6401}
			if group == 0 && member == 0 {
				roster = []int{6101, 6201, 6301, 6401, 6102, 6202}
			}
			seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
			if member <= 1 {
				saveDeliveryFormation(t, c, "imperial-fixture-lineup", len(roster), 6401)
				copyDeliveryConflictFormation(t, c, formation.Imperial, len(roster), "imperial-fixture-preset")
			}
			if member == 0 {
				doDeliveryLegionWrite(t, c, imperial.Command{Action: "create", Name: "皇城验证" + strconv.FormatInt(card.Role.RoleID, 36),
					Open: true, RequestID: "imperial-create-club"}, &clubs[group])
			} else {
				var joined imperial.Legion
				doDeliveryLegionWrite(t, c, imperial.Command{Action: "apply", Legion: clubs[group].ID, RequestID: "imperial-join-club"}, &joined)
				if joined.ID != clubs[group].ID {
					t.Fatalf("participant joined unexpected legion: %+v", joined)
				}
			}
		}
	}

	a, support := roles[0][0].use(harness), roles[0][1].use(harness)
	b, voter := roles[1][0].use(harness), roles[1][1].use(harness)
	winnerID, rivalID := clubs[0].ID, clubs[1].ID
	at.set(days(3, 22, 1))
	firstRoster := deliveryImperialRoster(roles[0])
	natural := clock.Now()
	thursday := clock.WeekStart(natural).AddDate(0, 0, 3)
	if !natural.Before(thursday.Add(22*time.Hour)) && natural.Before(thursday.AddDate(0, 0, 1).Add(19*time.Hour+55*time.Minute)) {
		native := firstRoster
		native.RequestID = "imperial-natural-roster"
		var row deliveryImperialRegistration
		doDeliveryLegionWrite(t, roles[0][0].route, native, &row)
		if len(row.Roster) != 5 || row.Legion != winnerID {
			t.Fatalf("natural-time registration disagrees: %+v", row)
		}
		t.Logf("imperial registration HTTP 200/0 at %s at Shanghai %s for five members", base.base, natural.Format(time.RFC3339))
	} else {
		_ = readDeliveryImperialEvent(t, roles[0][0].route)
		roles[0][0].route.post("imperial.command", firstRoster).decode(t, http.StatusConflict, 40985, nil)
		t.Logf("imperial natural event read and registration-window rejection at %s", natural.Format(time.RFC3339))
	}
	four := firstRoster
	four.Members, four.RequestID = four.Members[:4], "imperial-roster-too-short"
	a.post("imperial.command", four).decode(t, http.StatusConflict, 40985, nil)
	support.post("imperial.command", firstRoster).decode(t, http.StatusForbidden, 40385, nil)
	var registered deliveryImperialRegistration
	doDeliveryLegionWrite(t, a, firstRoster, &registered)
	at.set(at.now().Add(time.Second))
	doDeliveryLegionWrite(t, b, deliveryImperialRoster(roles[1]), &registered)
	if len(registered.Roster) != 5 || registered.Legion != rivalID {
		t.Fatalf("second clan registration disagrees: %+v", registered)
	}
	t.Logf("imperial simulated week=%s signed both five-member rosters; four-member HTTP 409/40985, member office HTTP 403/40385", monday.Format("20060102"))
	for offset, phase := range []string{"friday", "saturday"} {
		when := days(4+offset, 20, 0)
		tick(when)
		view := readDeliveryImperialEvent(t, a)
		if view.Room == nil || view.Room.Phase != phase || !slices.Equal(view.Room.Members, []int64{winnerID, rivalID}) {
			t.Fatalf("imperial %s matchmaking did not pair both legions", phase)
		}
		var team deliveryImperialTeam
		doDeliveryLegionWrite(t, a, imperial.Command{Action: "deploy", RequestID: "imperial-" + phase + "-deploy"}, &team)
		supply := "supply" + strings.TrimPrefix(team.At, "camp")
		doDeliveryLegionWrite(t, a, imperial.Command{Action: "march", Key: supply, RequestID: "imperial-" + phase + "-march"}, &team)
		tick(when.Add(2 * time.Minute))
		view = readDeliveryImperialEvent(t, a)
		if view.Room == nil || view.Room.Teams[roles[0][0].card.Role.RoleID].At != supply || view.Room.Scores[winnerID].Points <= 0 {
			t.Fatalf("imperial %s did not persist movement and scoring", phase)
		}
		t.Logf("imperial %s matched both clubs at %s, arrived at %s and scored %d",
			phase, when.Format(time.RFC3339), supply, view.Room.Scores[winnerID].Points)
	}
	tick(days(5, 22, 0))
	var ballot struct {
		Remaining int64 `json:"remaining_tickets"`
	}
	doDeliveryLegionWrite(t, voter, imperial.Command{Action: "prediction", Legion: winnerID, Amount: 100, RequestID: "imperial-predict"}, &ballot)
	if ballot.Remaining != 900 {
		t.Fatalf("imperial prediction remaining=%d want 900", ballot.Remaining)
	}
	voter.post("imperial.command", imperial.Command{Action: "prediction", Legion: winnerID, Amount: 901, RequestID: "imperial-predict-over"}).
		decode(t, http.StatusConflict, 40986, nil)
	t.Log("imperial prediction HTTP 200/0: 100 tickets accepted once; excess vote HTTP 409/40986")
	if len(finalScenario) > 0 {
		finalScenario[0](roles[0][0], harness.URL, at, days(6, 20, 0), tick)
		return
	}

	var previousPayloads int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM imperial_battle_reports WHERE server_id=1001").Scan(&previousPayloads); err != nil {
		t.Fatal(err)
	}
	resolveHall := func(when time.Time) {
		t.Helper()
		at.set(when)
		failure := errors.New("fixture report failure after both memberships were written")
		repo.reportFailure = failure
		if err := mode.Tick(ctx, 1001, when); !errors.Is(err, failure) {
			t.Fatalf("expected the report-write error to fail the enclosing battle transaction: %v", err)
		}
		if repo.reportFailure != nil {
			t.Fatal("the controlled report failure was not reached")
		}
		failed := readDeliveryImperialEvent(t, b)
		if failed.Room == nil || failed.Room.Teams[roles[1][0].card.Role.RoleID].RespawnAt != 0 ||
			failed.Room.Teams[roles[1][0].card.Role.RoleID].At != "gate1" ||
			len(readDeliveryImperialReports(t, a)) != 0 || len(readDeliveryImperialReports(t, b)) != 0 {
			t.Fatal("failed report persistence leaked a participant report or a battle outcome")
		}
		var payloads, memberships int
		err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM imperial_battle_reports WHERE server_id=1001),
			(SELECT COUNT(*) FROM imperial_battle_report_roles WHERE origin_server_id=1001 AND role_id IN (?,?))`,
			roles[0][0].card.Role.RoleID, roles[1][0].card.Role.RoleID).Scan(&payloads, &memberships)
		if err != nil || payloads != previousPayloads || memberships != 0 {
			t.Fatalf("aborted battle transaction kept database rows: %d/%d error=%v", payloads, memberships, err)
		}
		t.Log("controlled report save failure rolled back the payload, both memberships and the scheduled room outcome")
		tick(when)
		tick(when)
	}
	playDeliveryImperialFinal(t, at, tick, resolveHall, days(6, 20, 0), a, support, b, roles, clubs)
	roles[0][0].route = reloginTutorialRole(t, roles[0][0].route, roles[0][0].login, roles[0][0].card)
	a = roles[0][0].use(harness)
	if restored := readDeliveryImperialEvent(t, a); restored.Room == nil || restored.Room.Nodes["hall"].Legion != winnerID {
		t.Fatal("imperial hall control did not survive relogin")
	}
	originalReport := checkDeliveryImperialBattleReport(t, a, b, support, roles)
	tick(days(6, 21, 5))
	tick(at.now())
	settled := readDeliveryImperialEvent(t, a)
	if settled.Regent != winnerID || !slices.Equal(settled.Ranking, []int64{winnerID, rivalID}) ||
		settled.Auction == nil || len(settled.Auction.Eligible) != 2 {
		t.Fatalf("imperial ranked settlement or auction eligibility differs: regent=%d ranking=%v", settled.Regent, settled.Ranking)
	}
	rankGrants := []inventory.Delta{{Asset: "imperial_seal", Amount: 1200}, {Asset: "gold", Amount: 240}, {Asset: "merit_badge", Amount: 180}}
	for _, player := range roles[0][:2] {
		claimDeliveryImperialMail(t, player.route, "皇城军团名次奖励", mail.CategoryRankReward, rankGrants)
	}
	notice := findDeliveryImperialMail(t, roles[1][1].route, "皇城冠军竞猜奖励")
	if len(notice.Grants) != 1 || notice.Grants[0].Asset != "imperial_seal" || notice.Grants[0].Amount <= 0 {
		t.Fatalf("imperial prediction did not settle: %+v", notice.Grants)
	}
	claimDeliveryImperialMail(t, roles[1][1].route, notice.Subject, mail.CategorySystem, notice.Grants)
	t.Logf("imperial final ranked %v, two eligible rank mails and prediction payout=%+v, repeated Tick idempotent", settled.Ranking, notice.Grants)
	if afterAwards != nil {
		afterAwards(db, roles[0][0], roles[1][1])
		return
	}

	bidDeliveryImperialAuction(t, ctx, deps.assets, a, support, roles[0], roles[0][2].use(harness), settled)
	if worldProbe {
		mount := slices.IndexFunc(settled.Auction.Lots, func(lot deliveryImperialLot) bool { return lot.ID == "mount" }) + 1
		if mount <= 0 {
			t.Fatal("champion auction is missing the scheduled-settlement lot")
		}
		var pending deliveryImperialLot
		doDeliveryLegionWrite(t, a, imperial.Command{Action: "bid", Index: mount, Amount: 600, RequestID: "bi-auction-scheduled"}, &pending)
		if pending.Done || pending.Price != 600 {
			t.Fatal("the reserved bid may only close at auction end")
		}
		tick(days(6, 21, 36))
		tick(at.now())
		ended := readDeliveryImperialEvent(t, a)
		if ended.Auction == nil || !ended.Auction.Lots[mount-1].Done || ended.Auction.Lots[mount-1].Price != 600 {
			t.Fatal("scheduled auction close did not finalize the standing bid")
		}
		verifyDeliveryWorldImperial(t, base, at.now(), settled.Week, winnerID, rivalID)
	}
	if os.Getenv("SANGUO_TEST_IMPERIAL_EXPORT_LOGIN") == "1" {
		for i, name := range []string{"defender", "attacker"} {
			player := roles[i][0]
			input := encodeDeliveryReportID(originalReport.ID)
			var native imperial.BattleReport
			player.route.post("imperial.report", input).decode(t, http.StatusOK, 0, &native)
			if native.ViewerSide != 1-i {
				t.Fatalf("native imperial report has wrong side for the %s: %d", name, native.ViewerSide)
			}
			exportDeliveryWindowsRole(t, "unity-18089-imperial-"+name+".json", player.route, player.login, player.card,
				map[string]any{"report_id": input["report_id"], "viewer_side": native.ViewerSide})
		}
		t.Log("exported both native perspectives of the same report; cap fixtures are omitted for these two UI roles")
		return
	}
	checkDeliveryImperialReportWindow(t, ctx, db, repo.MySQLRepo, at, a, roles[0][0].card.Role, originalReport, previousPayloads)
}

func deliveryImperialRoster(roles [5]deliverySeasonRole) imperial.Command {
	cmd := imperial.Command{Action: "register", RequestID: "imperial-roster"}
	for _, player := range roles {
		cmd.Members = append(cmd.Members, player.card.Role.RoleID)
	}
	return cmd
}

func playDeliveryImperialFinal(t *testing.T, at *deliverySeasonClock, tick, resolveHall func(time.Time), final time.Time,
	a, support, b deliveryRequestClient, roles [2][5]deliverySeasonRole, clubs [2]imperial.Legion) {
	t.Helper()
	mainID, supportID := roles[0][0].card.Role.RoleID, roles[0][1].card.Role.RoleID
	rivalID := roles[1][0].card.Role.RoleID
	tick(final)
	var camps map[int64]string
	doDeliveryLegionWrite(t, a, imperial.Command{Action: "camp", Index: 1, RequestID: "imperial-final-camp"}, &camps)
	doDeliveryLegionWrite(t, b, imperial.Command{Action: "camp", Index: 2, RequestID: "imperial-final-camp"}, &camps)
	if camps[clubs[0].ID] != "camp1" || camps[clubs[1].ID] != "camp2" {
		t.Fatalf("imperial final camp assignments=%+v", camps)
	}
	var team deliveryImperialTeam
	for _, client := range []deliveryRequestClient{a, support, b} {
		doDeliveryLegionWrite(t, client, imperial.Command{Action: "deploy", RequestID: "imperial-final-deploy"}, &team)
	}
	doDeliveryLegionWrite(t, a, imperial.Command{Action: "equip", Key: "ram", RequestID: "imperial-final-ram"}, &team)
	if team.Equipment != "ram" {
		t.Fatalf("imperial siege equipment is %q", team.Equipment)
	}
	for i, client := range []deliveryRequestClient{a, support, b} {
		supply := "supply1"
		if i == 2 {
			supply = "supply2"
		}
		doDeliveryLegionWrite(t, client, imperial.Command{Action: "march", Key: supply, RequestID: "imperial-final-supply"}, &team)
	}
	tick(final.Add(45 * time.Second))
	breach := imperial.Command{Action: "march", Key: "gate1", RequestID: "imperial-final-gate-march"}
	a.post("imperial.command", breach).decode(t, http.StatusConflict, 40985, nil)
	doDeliveryLegionWrite(t, support, imperial.Command{Action: "hit_gate", Key: "gate1", RequestID: "imperial-support-siege"}, &team)
	for i := 0; i < 8; i++ {
		view := readDeliveryImperialEvent(t, a)
		if view.Room == nil {
			t.Fatal("imperial finals window opened without a room")
		}
		if view.Room.Gates["gate1"] == 0 {
			break
		}
		doDeliveryLegionWrite(t, a, imperial.Command{Action: "hit_gate", Key: "gate1", RequestID: fmt.Sprintf("imperial-siege-%d", i)}, &team)
		tick(at.now().Add(20 * time.Second))
	}
	view := readDeliveryImperialEvent(t, a)
	if view.Room == nil || view.Room.Phase != "final" || view.Room.Gates["gate1"] != 0 || view.Room.Scores[clubs[0].ID].GateDamage != 10000 ||
		view.Room.Contributions[mainID].Points <= 0 || view.Room.Contributions[supportID].Points <= 0 {
		t.Fatal("imperial siege did not open the gate and record both contributors")
	}
	t.Log("imperial final Gate 1: blocked entry before siege HTTP 409/40985, gate HP 10000→0 with ram and two participants")
	doDeliveryLegionWrite(t, a, breach, &team)
	tick(at.now().Add(45 * time.Second))
	hall := imperial.Command{Action: "march", Key: "hall", RequestID: "imperial-final-hall"}
	a.post("imperial.command", hall).decode(t, http.StatusConflict, 40985, nil)
	tick(final.Add(20 * time.Minute))
	doDeliveryLegionWrite(t, a, hall, &team)
	tick(at.now().Add(45 * time.Second))
	doDeliveryLegionWrite(t, b, breach, &team)
	tick(at.now().Add(45 * time.Second))
	doDeliveryLegionWrite(t, b, hall, &team)
	resolveHall(at.now().Add(45 * time.Second))
	view = readDeliveryImperialEvent(t, a)
	if view.Room == nil || view.Room.Nodes["hall"].Legion != clubs[0].ID || view.Room.Teams[mainID].At != "hall" ||
		view.Room.Teams[rivalID].RespawnAt <= at.now().Unix() || view.Room.Scores[clubs[0].ID].HallSeconds <= 0 {
		t.Fatal("imperial hall defense or elapsed scoring did not settle as expected")
	}
	t.Logf("imperial hall remained under legion %d after enemy arrival, enemy respawn=%d, hall score=%d",
		clubs[0].ID, view.Room.Teams[rivalID].RespawnAt, view.Room.Scores[clubs[0].ID].Points)
}

func readDeliveryImperialReports(t *testing.T, c deliveryRequestClient) []imperial.BattleReportSummary {
	t.Helper()
	var reports imperial.BattleReportList
	c.post("imperial.reports", struct{}{}).decode(t, http.StatusOK, 0, &reports)
	return reports.Reports
}

func checkDeliveryImperialBattleReport(t *testing.T, a, b, outsider deliveryRequestClient, roles [2][5]deliverySeasonRole) imperial.BattleReport {
	t.Helper()
	forDefender, forAttacker := readDeliveryImperialReports(t, a), readDeliveryImperialReports(t, b)
	if len(forDefender) != 1 || len(forAttacker) != 1 || forDefender[0].ID <= 0 || forDefender[0].ID != forAttacker[0].ID ||
		forDefender[0].Mode != "imperial" || forDefender[0].WinnerSide != 1 || forDefender[0].ViewerSide != 1 || forAttacker[0].ViewerSide != 0 {
		t.Fatalf("imperial report after scheduled fight has incorrect perspective: defender=%+v attacker=%+v", forDefender, forAttacker)
	}
	input := encodeDeliveryReportID(forDefender[0].ID)
	var defended, attacked imperial.BattleReport
	a.post("imperial.report", input).decode(t, http.StatusOK, 0, &defended)
	b.post("imperial.report", input).decode(t, http.StatusOK, 0, &attacked)
	outsider.post("imperial.report", input).decode(t, http.StatusNotFound, 40485, nil)
	if len(readDeliveryImperialReports(t, outsider)) != 0 || defended.BattleReportSummary != forDefender[0] ||
		attacked.BattleReportSummary != forAttacker[0] || defended.Presentation.SceneType != "imperial" ||
		defended.Presentation.ConfigVersion == "" || defended.Node != "hall" || defended.Phase != "final" ||
		defended.Defender.RoleID != roles[0][0].card.Role.RoleID || defended.Attacker.RoleID != roles[1][0].card.Role.RoleID ||
		len(defended.Presentation.InitialUnits) != 7 || defended.Replay.WinnerSide != 1 || len(defended.Replay.Events) == 0 {
		t.Fatalf("imperial report payload or accessibility differs: report_id=%d defender=%d attacker=%d node=%s",
			defended.ID, defended.Defender.RoleID, defended.Attacker.RoleID, defended.Node)
	}
	attacked.ViewerSide = defended.ViewerSide
	if !reflect.DeepEqual(defended, attacked) {
		t.Fatal("attacker and defender received different authoritative battle data")
	}
	unitIDs := make(map[string]int, len(defended.Presentation.InitialUnits))
	for _, unit := range defended.Presentation.InitialUnits {
		if unit.UnitID == "" || unit.GeneralID <= 0 {
			t.Fatalf("missing initial deployment identity: %+v", unit)
		}
		unitIDs[unit.UnitID] = unit.Side
	}
	for _, unit := range defended.Replay.FinalUnits {
		if side, exists := unitIDs[unit.UnitID]; !exists || side != unit.Side {
			t.Fatalf("final unit %s has no matching initial unit on side %d", unit.UnitID, unit.Side)
		}
	}
	t.Logf("imperial actual hall report %d: both actors HTTP 200/0 same 7 unit deployments and %d replay ticks, respective sides 1/0; same-legion bystander HTTP 404/40485",
		defended.ID, defended.Replay.TotalTicks)
	return defended
}

func checkDeliveryImperialReportWindow(t *testing.T, ctx context.Context, db *sql.DB, repo *imperial.MySQLRepo,
	at *deliverySeasonClock, c deliveryRequestClient, role model.Role, report imperial.BattleReport, previousPayloads int) {
	t.Helper()
	now := at.now()
	input := encodeDeliveryReportID(report.ID)
	at.set(report.PlayedAt.Add(7*24*time.Hour + time.Second))
	c.post("imperial.report", input).decode(t, http.StatusNotFound, 40485, nil)
	at.set(now)
	c.post("imperial.report", encodeDeliveryReportID(0)).decode(t, http.StatusBadRequest, 40085, nil)
	var payloads, members int
	err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM imperial_battle_reports WHERE server_id=?),
		(SELECT COUNT(*) FROM imperial_battle_report_roles WHERE report_id=?)`, role.ServerID, report.ID).Scan(&payloads, &members)
	if err != nil || payloads != previousPayloads+1 || members != 2 {
		t.Fatalf("imperial replay after scheduled retry and duplicate jobs: payloads=%d members=%d error=%v", payloads, members, err)
	}
	err = repo.Within(ctx, func(tx context.Context) error {
		for i := range 52 {
			fixture := report
			fixture.PlayedAt = now.Add(-time.Minute)
			if err := repo.SaveBattleReport(tx, fmt.Sprintf("fixture-report-cap-%d-%d", report.ID, i), fixture); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c.post("imperial.report", input).decode(t, http.StatusNotFound, 40485, nil)
	listed := readDeliveryImperialReports(t, c)
	if len(listed) != 50 {
		t.Fatalf("imperial reports shows %d rather than 50", len(listed))
	}
	for i := 1; i < len(listed); i++ {
		if !listed[i].PlayedAt.Equal(listed[0].PlayedAt) || listed[i-1].ID <= listed[i].ID {
			t.Fatalf("reports at the same instant must use descending exact IDs: %+v", listed[i])
		}
	}
	var explain []byte
	err = db.QueryRowContext(ctx, `EXPLAIN FORMAT=JSON SELECT report_id,played_at,viewer_side,winner_side FROM imperial_battle_report_roles
		WHERE origin_server_id=? AND role_id=? AND played_at>=? ORDER BY played_at DESC,report_id DESC LIMIT 50`,
		role.OriginServerID, role.RoleID, now.Add(-7*24*time.Hour)).Scan(&explain)
	plan := string(explain)
	if err != nil || !strings.Contains(plan, `"key": "idx_imperial_recent_reports"`) ||
		!strings.Contains(plan, `"using_index": true`) || strings.Contains(plan, `"using_filesort": true`) ||
		strings.Contains(plan, "payload_json") {
		t.Fatalf("imperial report list is not an index-only projection: %s (%v)", plan, err)
	}
	t.Log("actual replay persisted once outside room JSON, 7-day and 50-entry bounds apply to detail, ties use descending ID, MySQL covering index avoids payload reads and filesort")
}

func bidDeliveryImperialAuction(t *testing.T, ctx context.Context, assets *inventory.Service, a, support deliveryRequestClient,
	home [5]deliverySeasonRole, unqualified deliveryRequestClient, settled deliveryImperialEvent) {
	t.Helper()
	index := slices.IndexFunc(settled.Auction.Lots, func(lot deliveryImperialLot) bool { return lot.ID == "tally" }) + 1
	if index <= 0 {
		t.Fatal("imperial champion auction is missing the tally lot")
	}
	bid := imperial.Command{Action: "bid", Index: index, Amount: 300, RequestID: "imperial-tally-bid"}
	unqualified.post("imperial.command", bid).decode(t, http.StatusForbidden, 40385, nil)
	var auction deliveryImperialLot
	beforeA, beforeSupport := home[0].route.balances(t)["gold"], home[1].route.balances(t)["gold"]
	doDeliveryLegionWrite(t, a, bid, &auction)
	if auction.Buyer.RoleID != home[0].card.Role.RoleID || home[0].route.balances(t)["gold"] != beforeA-300 {
		t.Fatal("imperial initial bid was not frozen once")
	}
	bid.Amount, bid.RequestID = 330, "imperial-tally-raise"
	doDeliveryLegionWrite(t, support, bid, &auction)
	if auction.Buyer.RoleID != home[1].card.Role.RoleID || home[0].route.balances(t)["gold"] != beforeA ||
		home[1].route.balances(t)["gold"] != beforeSupport-330 {
		t.Fatal("imperial outbid did not refund the previous bidder and freeze the new bid")
	}
	if err := assets.ApplyWithReason(ctx, home[1].card.Role, "delivery:auction-fund", "delivery.fixture",
		[]inventory.Delta{{Asset: "gold", Amount: 1000}}); err != nil {
		t.Fatal(err)
	}
	t.Log("imperial auction fixture: seeded only the new second bidder with 1000 gold")
	bid.Buyout, bid.RequestID = true, "imperial-tally-buyout"
	doDeliveryLegionWrite(t, support, bid, &auction)
	if !auction.Done || auction.Price != 1200 || home[1].route.balances(t)["gold"] != beforeSupport+1000-1200 {
		t.Fatal("imperial buyout did not debit the outstanding bid and close the lot")
	}
	claimDeliveryImperialMail(t, home[1].route, "军团拍卖成交", mail.CategoryPurchase, []inventory.Delta{{Asset: "tiger_tally", Amount: 12}})
	for _, player := range home[:2] {
		claimDeliveryImperialMail(t, player.route, "军团拍卖分红", mail.CategorySystem, []inventory.Delta{{Asset: "gold", Amount: 540}})
	}
	t.Log("imperial auction HTTP 200/0: 300 freeze, 330 raise and refund, 1200 buyout, 12 tiger tallies, two 540-gold dividends after tax")
}

func readDeliveryImperialEvent(t *testing.T, c deliveryRequestClient) deliveryImperialEvent {
	t.Helper()
	var result imperial.Result
	c.post("imperial.command", imperial.Command{Action: "event"}).decode(t, http.StatusOK, 0, &result)
	var view deliveryImperialEvent
	if err := json.Unmarshal(result.Data, &view); err != nil {
		t.Fatal(err)
	}
	return view
}

func findDeliveryImperialMail(t *testing.T, c deliveryRequestClient, subject string) mail.Letter {
	t.Helper()
	var inbox mail.Page
	c.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	var found mail.Letter
	copies := 0
	for _, row := range inbox.Letters {
		if row.Subject == subject {
			copies++
			found = row
		}
	}
	if copies != 1 {
		t.Fatalf("mail %s observed %d copies want 1", subject, copies)
	}
	return found
}

func claimDeliveryImperialMail(t *testing.T, c deliveryRequestClient, subject string, category mail.Category, grants []inventory.Delta) {
	t.Helper()
	letter := findDeliveryImperialMail(t, c, subject)
	if letter.ID <= 0 || letter.ClaimedAt != nil || letter.Category != category || !slices.Equal(letter.Grants, grants) {
		t.Fatalf("mail %s expected category=%s rewards=%+v got=%+v", subject, category, grants, letter)
	}
	before := c.balances(t)
	input := struct {
		ID string `json:"mail_id"`
	}{strconv.FormatInt(letter.ID, 10)}
	var claimed, again mail.Letter
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &claimed)
	c.post("mail.claim", input).decode(t, http.StatusOK, 0, &again)
	if claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, again) {
		t.Fatalf("mail %s did not preserve the first claim on retry", subject)
	}
	verifyDeliverySpecialGrants(t, before, c.balances(t), grants)
}
