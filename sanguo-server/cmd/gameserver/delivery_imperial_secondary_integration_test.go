package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/operations"
)

const secondaryImperialEnvironment = "SANGUO_TEST_IMPERIAL_SECONDARY_"

func openSecondaryImperialRealm(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	base, db := openDeliveryIsolatedRealm(t, secondaryImperialEnvironment, "http://127.0.0.1:18101", "sanguo_delivery_imperial_secondary_test")
	if _, err := db.Exec(`UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY)) WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	return base, db
}

func TestRealImperialSecondaryKeepsPrimary(t *testing.T) {
	base, db := openSecondaryImperialRealm(t)
	runDeliveryImperialRankedFinalInRealm(t, base, db, nil)
}

type tierImperialLegion struct {
	id      int64
	members [5]deliverySeasonRole
}

type tierImperialRound struct {
	db        *sql.DB
	clock     *deliverySeasonClock
	harness   *httptest.Server
	monday    time.Time
	tick      func(time.Time)
	legions   map[int64]tierImperialLegion
	formation map[int][]int64
}

func TestRealImperialSecondaryAndTertiarySeasons(t *testing.T) {
	base, db := openSecondaryImperialRealm(t)
	const size = 25
	legions := make([]tierImperialLegion, 0, size)
	for i := 0; i < size; i++ {
		legions = append(legions, createTierImperialLegion(t, base, db))
	}
	for _, scenario := range []struct {
		count int
		sizes []int
	}{{9, []int{8, 1}}, {12, []int{8, 4}}, {17, []int{8, 5, 4}}, {25, []int{8, 8, 5, 4}}} {
		t.Run(strconv.Itoa(scenario.count)+"-legions", func(t *testing.T) {
			r := openTierImperialRound(t, db, legions[:scenario.count], scenario.sizes)
			switch scenario.count {
			case 9:
				playTierImperialPractice(t, r)
			case 25:
				playTierImperialBattles(t, r)
			default:
				assertTierImperialSettlement(t, r, nil)
			}
		})
	}
}

func createTierImperialLegion(t *testing.T, base deliveryRequestClient, db *sql.DB) tierImperialLegion {
	t.Helper()
	var club tierImperialLegion
	for i := range club.members {
		client, login, card := createDeliveryRole(t, base, 1001, "imptier")
		club.members[i] = deliverySeasonRole{client, login, card}
		var roster []int
		if i == 0 {
			roster = []int{6101, 6201, 6301, 6401, 6102, 6202}
		}
		seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
		var joined imperial.Legion
		if i == 0 {
			doDeliveryLegionWrite(t, client, imperial.Command{Action: "create", Name: "郡王验证" + strconv.FormatInt(card.RoleID, 36), Open: true,
				RequestID: "county-create"}, &joined)
			club.id = joined.ID
			saveDeliveryFormation(t, client, "county-lineup", 6, 6401)
			copyDeliveryConflictFormation(t, client, formation.Imperial, 6, "county-field-lineup")
		} else {
			doDeliveryLegionWrite(t, client, imperial.Command{Action: "apply", Legion: club.id, RequestID: "county-join"}, &joined)
		}
		if club.id <= 0 || joined.ID != club.id {
			t.Fatal("could not establish an actual five-member legion")
		}
	}
	return club
}

func openTierImperialRound(t *testing.T, db *sql.DB, clubs []tierImperialLegion, sizes []int) tierImperialRound {
	t.Helper()
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := imperial.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	t.Cleanup(cancel)
	monday := chooseDeliverySeasonWeek(t, func(at time.Time) (bool, error) {
		var count int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM imperial_state WHERE server_id=1001 AND scope_id=0 AND state_key=?`, "war:"+at.Format("20060102")).Scan(&count)
		return count != 0, err
	})
	at := &deliverySeasonClock{}
	roster := &deliveryImperialClockRepo{MySQLRepo: imperial.NewMySQLRepo(db, deps.ids)}
	mode := imperial.NewService(rules, roster, deps.teams, deps.accounts, deps.assets, deps.mailbox, deps.ids, func() (string, *battle.RuleSet) {
		published := deps.catalog.Battle()
		return published.Version, published.Rules
	}, at.now).WithReportWindow(7*24*time.Hour, 50)
	analytics, err := operations.NewWorldAnalytics(db, deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	mode.WithWorldAnalytics(analytics)
	r := tierImperialRound{db: db, clock: at, harness: deps.handler(t, imperial.NewHandler(mode)), monday: monday, legions: make(map[int64]tierImperialLegion),
		formation: make(map[int][]int64)}
	r.tick = func(when time.Time) {
		t.Helper()
		at.set(when)
		if err := mode.Tick(ctx, 1001, when); err != nil {
			t.Fatalf("actual imperial scheduler at %s: %v", when, err)
		}
	}
	at.set(r.day(3, 22, 1))
	for _, club := range clubs {
		captain := club.members[0]
		club.members[0].route = reloginTutorialRole(t, captain.route, captain.login, captain.card)
		r.legions[club.id] = club
		request := deliveryImperialRoster(club.members)
		request.RequestID += "-" + monday.Format("20060102")
		var enrolled deliveryImperialRegistration
		doDeliveryLegionWrite(t, r.captain(club.id), request, &enrolled)
		if enrolled.Legion != club.id || len(enrolled.Roster) != len(club.members) {
			t.Fatal("formal imperial registration returned the wrong members")
		}
		at.set(at.now().Add(time.Second))
	}
	for _, phase := range []struct {
		day  int
		name string
	}{{4, "friday"}, {5, "saturday"}} {
		r.tick(r.day(phase.day, 20, 0))
		for i, club := range clubs {
			v := readDeliveryImperialEvent(t, r.captain(club.id))
			participant := v.Room != nil && v.Room.Phase == phase.name && slices.Contains(v.Room.Members, club.id)
			if phase.day == 4 && !participant || phase.day == 5 && participant != (i < 16) {
				t.Fatalf("unexpected actual %s eligibility for seed %d", phase.name, i+1)
			}
		}
		r.tick(r.day(phase.day, 20, 30))
	}
	r.tick(r.day(6, 20, 0))
	indices := make(map[int]int)
	for _, club := range clubs {
		view := readDeliveryImperialEvent(t, r.captain(club.id))
		if view.Room == nil || view.Room.Phase != "final" || !slices.Contains(view.Room.Members, club.id) || len(view.Room.Gates) != 4 {
			t.Fatalf("registered legion %d did not receive its route and four-gate final", club.id)
		}
		first := view.Room.StartRank
		if previous := r.formation[first]; previous != nil && !slices.Equal(previous, view.Room.Members) {
			t.Fatal("club members observed inconsistent room allocation")
		}
		r.formation[first] = view.Room.Members
		indices[first] = view.Room.Index
	}
	if len(r.formation) != len(sizes) {
		t.Fatalf("actual final group count=%d expected %d", len(r.formation), len(sizes))
	}
	start := 1
	seen := make(map[int64]bool)
	for index, size := range sizes {
		if len(r.formation[start]) != size || indices[start] != index {
			t.Fatalf("rank %d actual group index=%d size=%d, expected index=%d size=%d", start, indices[start], len(r.formation[start]), index, size)
		}
		for _, id := range r.formation[start] {
			if seen[id] || r.legions[id].id == 0 {
				t.Fatalf("actual Sunday allocation duplicated or introduced legion %d", id)
			}
			seen[id] = true
		}
		start += size
	}
	t.Logf("actual Friday qualifiers, Saturday semifinals and Sunday finals for %d five-member legions: room sizes %v, contiguous ranks 1–%d", len(clubs), sizes, len(seen))
	return r
}

func (r tierImperialRound) day(day, hour, minute int) time.Time {
	return r.monday.AddDate(0, 0, day).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

func (r tierImperialRound) captain(id int64) deliveryRequestClient {
	return r.legions[id].members[0].use(r.harness)
}

func (r tierImperialRound) assignCamps(t *testing.T, first int) {
	t.Helper()
	for i, id := range r.formation[first] {
		var camps map[int64]string
		doDeliveryLegionWrite(t, r.captain(id), imperial.Command{Action: "camp", Index: i + 1, RequestID: r.key("camp")}, &camps)
		if camps[id] != "camp"+strconv.Itoa(i+1) {
			t.Fatalf("actual camp allocation did not match seed order for rank %d", first)
		}
	}
}

func (r tierImperialRound) key(action string) string {
	return "county-" + action + "-" + r.monday.Format("20060102")
}

func (r tierImperialRound) command(t *testing.T, id int64, action, target string) deliveryImperialTeam {
	t.Helper()
	var team deliveryImperialTeam
	doDeliveryLegionWrite(t, r.captain(id), imperial.Command{Action: action, Key: target, RequestID: r.key(action + "-" + target)}, &team)
	return team
}

func playTierImperialPractice(t *testing.T, r tierImperialRound) {
	t.Helper()
	practice := r.formation[9][0]
	r.clock.set(r.day(6, 19, 35))
	r.captain(practice).post("imperial.command", imperial.Command{Action: "prediction", Amount: 1, Legion: practice, RequestID: r.key("practice-predict")}).
		decode(t, http.StatusBadRequest, 40085, nil)
	r.tick(r.day(6, 20, 0))
	r.assignCamps(t, 9)
	r.command(t, practice, "deploy", "")
	r.command(t, practice, "equip", "ram")
	r.command(t, practice, "march", "supply1")
	r.tick(r.clock.now().Add(45 * time.Second))
	r.command(t, practice, "hit_gate", "gate1")
	r.tick(r.clock.now().Add(20 * time.Second))
	if view := readDeliveryImperialEvent(t, r.captain(practice)); view.Room == nil || view.Room.Gates["gate1"] >= 10000 {
		t.Fatal("rank-9 practice did not record an actual authorized siege contribution")
	}
	assertTierImperialSettlement(t, r, map[int64]int{practice: 9})
	if view := readDeliveryImperialEvent(t, r.captain(practice)); view.Auction != nil {
		t.Fatal("single-member rank-9 practice unexpectedly produced an auction")
	}
	r.captain(practice).post("imperial.command", imperial.Command{Action: "bid", Index: 1, Amount: 300, RequestID: r.key("practice-bid")}).
		decode(t, http.StatusNotFound, 40485, nil)
	t.Log("single-legion rank-9 practice used actual siege contribution, granted the rank-9 base award, refused self-prediction and produced no auction")
}

func playTierImperialBattles(t *testing.T, r tierImperialRound) {
	t.Helper()
	type actors struct {
		start int
		guard int64
		rival int64
	}
	var contests []actors
	for _, start := range []int{9, 17} {
		r.assignCamps(t, start)
		guard, rival := r.formation[start][0], r.formation[start][1]
		rivalClient := r.legions[rival].members[0].route
		saveDeliveryFormation(t, rivalClient, r.key("rival-one-unit-pve"), 1, 6401)
		copyDeliveryConflictFormation(t, rivalClient, formation.Imperial, 1, r.key("rival-one-unit"))
		r.command(t, guard, "deploy", "")
		r.command(t, rival, "deploy", "")
		if result := r.command(t, guard, "equip", "ram"); result.Equipment != "ram" || result.EquipRank != 1 {
			t.Fatal("secondary field did not equip ordinary siege machinery")
		}
		r.command(t, guard, "march", "supply1")
		r.command(t, rival, "march", "supply2")
		contests = append(contests, actors{start, guard, rival})
	}
	r.tick(r.clock.now().Add(45 * time.Second))
	for _, pair := range contests {
		r.captain(pair.guard).post("imperial.command", imperial.Command{Action: "march", Key: "gate1", RequestID: r.key("locked-gate")}).
			decode(t, http.StatusConflict, 40985, nil)
		r.command(t, pair.guard, "hit_gate", "gate1")
	}
	r.tick(r.clock.now().Add(20 * time.Second))
	for _, pair := range contests {
		view := readDeliveryImperialEvent(t, r.captain(pair.guard))
		if view.Room == nil || view.Room.Gates["gate1"] >= 10000 || view.Room.Scores[pair.guard].GateDamage <= 0 {
			t.Fatalf("rank %d actual siege failed to reduce gate HP through supply", pair.start)
		}
	}
	r.tick(r.day(6, 20, 20))
	for _, pair := range contests {
		view := readDeliveryImperialEvent(t, r.captain(pair.guard))
		if view.Room == nil || view.Room.Gates["gate1"] != 0 {
			t.Fatalf("rank %d room did not open the lowest-health gate at 20:20", pair.start)
		}
		r.command(t, pair.guard, "march", "gate1")
	}
	r.tick(r.clock.now().Add(45 * time.Second))
	for _, pair := range contests {
		r.command(t, pair.guard, "march", "hall")
	}
	r.tick(r.clock.now().Add(time.Minute))
	for _, pair := range contests {
		r.command(t, pair.rival, "march", "gate1")
	}
	r.tick(r.clock.now().Add(45 * time.Second))
	for _, pair := range contests {
		r.command(t, pair.rival, "march", "hall")
	}
	r.tick(r.clock.now().Add(time.Minute))
	winners := make(map[int64]int)
	for _, pair := range contests {
		fixture := r.legions[pair.guard].members[0]
		fresh := reloginTutorialRole(t, fixture.route, fixture.login, fixture.card)
		fresh.base = r.harness.URL
		view := readDeliveryImperialEvent(t, fresh)
		if view.Room == nil || view.Room.StartRank != pair.start || view.Room.Nodes["hall"].Legion != pair.guard || view.Room.Scores[pair.guard].Points <= 0 ||
			view.Room.Teams[r.legions[pair.rival].members[0].card.RoleID].RespawnAt <= r.clock.now().Unix() {
			t.Fatalf("rank %d hall contest was not isolated or did not restore across sign-in", pair.start)
		}
		defended, attacked := readDeliveryImperialReports(t, fresh), readDeliveryImperialReports(t, r.captain(pair.rival))
		if len(defended) != 1 || len(attacked) != 1 || defended[0].ID != attacked[0].ID {
			t.Fatalf("rank %d contested hall lacks one shared actual battle report", pair.start)
		}
		var report imperial.BattleReport
		fresh.post("imperial.report", encodeDeliveryReportID(defended[0].ID)).decode(t, http.StatusOK, 0, &report)
		if report.Node != "hall" || report.Replay.TotalTicks <= 0 || report.Presentation.ConfigVersion == "" {
			t.Fatalf("rank %d replay payload was not generated by the actual hall battle", pair.start)
		}
		winners[pair.guard] = pair.start
		t.Logf("rank %d room damaged Gate 1 from a supplied node, confirmed the 20:20 automatic opening, fought for the hall and restored the winning side after login, report %d (%d ticks)", pair.start,
			report.ID, report.Replay.TotalTicks)
	}
	assertTierImperialSettlement(t, r, winners)
	if os.Getenv("SANGUO_TEST_UNITY_IMPERIAL_DIVISIONS") == "1" {
		const listen = "127.0.0.1:18120"
		upstream := r.legions[contests[0].guard].members[0].route.base
		serveDeliveryUnityRealm(t, listen, upstream, r.harness.URL, r.clock, "imperial.command")
		for _, pair := range contests {
			player := r.legions[pair.guard].members[0]
			final := readDeliveryImperialEvent(t, player.use(r.harness)).FinalRoom
			if final == nil || final.SettledRank != pair.start {
				t.Fatalf("missing formal settlement context for rank %d", pair.start)
			}
			player.route.base = "http://" + listen
			fixture := "unity-18120-imperial-final-" + strconv.Itoa(pair.start) + ".json"
			exportDeliveryWindowsRole(t, fixture, player.route, player.login, player.card, map[string]any{
				"imperial_room": final.Index, "imperial_rank": final.SettledRank,
			})
			runDeliveryUnitySeason(t, player.route.base, fixture, "ImperialFinalDivisionSurvivesRelogin",
				"batch4-imperial-final-"+strconv.Itoa(pair.start)+"-formal.xml")
		}
	}
}

func assertTierImperialSettlement(t *testing.T, r tierImperialRound, winners map[int64]int) {
	t.Helper()
	when := r.day(6, 21, 5)
	r.tick(when)
	r.tick(when)
	primary := r.formation[1][0]
	final := readDeliveryImperialEvent(t, r.captain(primary))
	if len(final.Ranking) != len(r.legions) || final.Regent != final.Ranking[0] || !slices.Contains(r.formation[1], final.Regent) {
		t.Fatal("overall settlement omitted registered legions or displaced the primary Regent")
	}
	seen := make(map[int64]bool, len(final.Ranking))
	for first, ids := range r.formation {
		for _, id := range final.Ranking[first-1 : first-1+len(ids)] {
			if !slices.Contains(ids, id) || seen[id] {
				t.Fatal("settlement assigned a duplicate legion or used another division's reward band")
			}
			seen[id] = true
		}
	}
	for id, rank := range winners {
		club := r.legions[id]
		fixture := club.members[0]
		fixture.route = reloginTutorialRole(t, fixture.route, fixture.login, fixture.card)
		club.members[0] = fixture
		r.legions[id] = club
		recovered := readDeliveryImperialEvent(t, fixture.use(r.harness))
		if !slices.Equal(final.Ranking, recovered.Ranking) || recovered.Ranking[rank-1] != id {
			t.Fatalf("winner for rank %d did not restore the committed overall settlement", rank)
		}
		if division := recovered.FinalRoom; division == nil || division.SettledRank != rank || division.StartRank != rank ||
			division.LegionCount != len(r.formation[rank]) || division.PersonalContribution == nil ||
			*division.PersonalContribution < division.ContributionThreshold {
			t.Fatalf("rank %d persisted result omitted its final room or threshold: %+v", rank, division)
		}
		want := []inventory.Delta{{Asset: "imperial_seal", Amount: 450}, {Asset: "gold", Amount: 60}, {Asset: "merit_badge", Amount: 70}}
		if rank >= 17 {
			want = []inventory.Delta{{Asset: "imperial_seal", Amount: 350}, {Asset: "gold", Amount: 40}, {Asset: "merit_badge", Amount: 50}}
		}
		claimTierImperialRankMail(t, fixture.route, want)
		t.Logf("overall rank %d restored and credited once: %v", rank, want)
	}
	inactive := r.legions[final.Ranking[len(final.Ranking)-1]].members[4].route
	var inbox mail.Page
	inactive.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	if slices.ContainsFunc(inbox.Letters, func(row mail.Letter) bool { return row.Subject == "皇城军团名次奖励" && row.ClaimedAt == nil }) {
		t.Fatal("an inactive roster member received an Imperial rank award")
	}
	var top, secondary, tertiary, all int
	const counts = `SELECT COALESCE(SUM(JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.division'))='top'),0),
	 COALESCE(SUM(JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.division'))='secondary'),0),
	 COALESCE(SUM(JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.division'))='tertiary'),0),COUNT(*) FROM game_bi_world_events
	 WHERE logical_server_id=1001 AND event_kind='imperial_result' AND JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.season_id'))=?`
	if err := r.db.QueryRow(counts, r.monday.Format("20060102")).Scan(&top, &secondary, &tertiary, &all); err != nil ||
		top != len(r.formation[1]) || secondary != len(r.formation[9]) || tertiary != len(r.legions)-top-secondary || all != len(r.legions) {
		t.Fatalf("official rank BI does not distinguish all divisions: top=%d secondary=%d tertiary=%d all=%d: %v", top, secondary, tertiary, all, err)
	}
	t.Logf("rank BI separated %d primary, %d secondary and %d tertiary placements after repeated settlement", top, secondary, tertiary)
}

func claimTierImperialRankMail(t *testing.T, client deliveryRequestClient, want []inventory.Delta) {
	t.Helper()
	var inbox mail.Page
	client.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	var letters []mail.Letter
	for _, row := range inbox.Letters {
		if row.Subject == "皇城军团名次奖励" && row.ClaimedAt == nil {
			letters = append(letters, row)
		}
	}
	if len(letters) != 1 || letters[0].Category != mail.CategoryRankReward || !slices.Equal(letters[0].Grants, want) {
		t.Fatalf("expected one rank award %+v, found %+v", want, letters)
	}
	before := client.balances(t)
	input := map[string]string{"mail_id": strconv.FormatInt(letters[0].ID, 10)}
	var claimed, repeated mail.Letter
	client.post("mail.claim", input).decode(t, http.StatusOK, 0, &claimed)
	client.post("mail.claim", input).decode(t, http.StatusOK, 0, &repeated)
	if claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, repeated) {
		t.Fatal("rank mail retry did not return the original claim")
	}
	verifyDeliverySpecialGrants(t, before, client.balances(t), want)
}
