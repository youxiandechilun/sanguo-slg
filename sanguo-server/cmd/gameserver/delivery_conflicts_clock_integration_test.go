package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/sandtable"
)

type deliverySeasonClock struct{ unix atomic.Int64 }

func (c *deliverySeasonClock) set(at time.Time) { c.unix.Store(at.Unix()) }
func (c *deliverySeasonClock) now() time.Time {
	return time.Unix(c.unix.Load(), 0).In(clock.Location())
}

type deliverySeasonDependencies struct {
	configDir string
	catalog   *gamedata.Store
	ids       *snowflake.Generator
	accounts  *account.Service
	teams     *formation.Service
	assets    *inventory.Service
	mailbox   *mail.Service
}

func newDeliverySeasonDependencies(t *testing.T, db *sql.DB) deliverySeasonDependencies {
	t.Helper()
	dir := filepath.Join("..", "..", "configs")
	assets, ids := openDeliverySpecialAssets(t, db)
	catalog, err := gamedata.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	accountRules, err := account.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	formationRules, err := formation.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	mailRules, err := mail.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	accounts := account.NewService(account.NewMySQLRepo(db), assets, nil, ids, clock.Now, accountRules)
	teams := formation.NewService(formation.NewMySQLRepo(db), formationRules, func() (string, *growth.Baker) {
		published := catalog.Battle()
		return published.Version, published.Baker
	}, ids, growth.NewMySQLRepo(db))
	return deliverySeasonDependencies{
		configDir: dir, catalog: catalog, ids: ids, accounts: accounts, teams: teams, assets: assets,
		mailbox: mail.NewService(mail.NewMySQLRepo(db), assets, ids, clock.Now).WithRules(mailRules),
	}
}

func (d deliverySeasonDependencies) handler(t *testing.T, routes ...game.RoleRoutes) *httptest.Server {
	t.Helper()
	router := game.NewServer(&config.Config{ServerID: 1001, ConfigDir: d.configDir}, d.catalog).
		WithGameplay(d.accounts, account.ErrUnauthorized, routes...)
	harness := httptest.NewServer(router.Routes())
	t.Cleanup(harness.Close)
	return harness
}

type deliverySeasonRole struct {
	route deliveryRequestClient
	login deliveryCredentials
	card  account.RoleCard
}

type deliverySandtableClockRepo struct {
	*sandtable.MySQLRepo
	week  int
	mapID int64
}

func (r *deliverySandtableClockRepo) ActiveMaps(ctx context.Context, server int64, week int) ([]sandtable.MapKey, error) {
	maps, err := r.MySQLRepo.ActiveMaps(ctx, server, week)
	return slices.DeleteFunc(maps, func(key sandtable.MapKey) bool { return key.Week != r.week }), err
}

func (r *deliverySandtableClockRepo) Pending(ctx context.Context, server int64, limit int) ([]sandtable.Delivery, error) {
	deliveries, err := r.MySQLRepo.Pending(ctx, server, limit)
	return slices.DeleteFunc(deliveries, func(delivery sandtable.Delivery) bool { return r.mapID == 0 || delivery.MapID != r.mapID }), err
}

func (r deliverySeasonRole) use(harness *httptest.Server) deliveryRequestClient {
	c := r.route
	c.base = harness.URL
	return c
}

func chooseDeliverySeasonWeek(t *testing.T, used func(time.Time) (bool, error)) time.Time {
	t.Helper()
	monday := clock.WeekStart(clock.Now())
	const availableWeeks = 104
	for weeks := 1; weeks <= availableWeeks; weeks++ {
		future := monday.AddDate(0, 0, 7*weeks)
		occupied, err := used(future)
		if err != nil {
			t.Fatal(err)
		}
		if !occupied {
			return future
		}
	}
	t.Fatalf("no unused week in the next %d weeks of the isolated test database", availableWeeks)
	return time.Time{}
}

func TestRealBatch4SandtableSeason(t *testing.T) {
	base, db := openDeliveryConflictRealm(t)
	runDeliverySandtableSeason(t, base, db, nil, nil)
}

type deliverySandtableRun struct {
	ctx     context.Context
	rules   *sandtable.Rules
	clock   *deliverySeasonClock
	service *sandtable.Service
	repo    *deliverySandtableClockRepo
	key     sandtable.MapKey
	harness *httptest.Server
	roles   []deliverySeasonRole
}

func runDeliverySandtableSeason(t *testing.T, base deliveryRequestClient, db *sql.DB, afterAwards, afterStart func(deliverySandtableRun)) {
	t.Helper()
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := sandtable.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	monday := chooseDeliverySeasonWeek(t, func(at time.Time) (bool, error) {
		var count int
		err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sandtable_weeks WHERE server_id=1001 AND week_key=?", rules.Window(at).Week).Scan(&count)
		return count != 0, err
	})
	w := rules.Window(monday)
	seasonTime := &deliverySeasonClock{}
	seasonTime.set(w.Open.Add(time.Hour))
	repo := &deliverySandtableClockRepo{MySQLRepo: sandtable.NewMySQLRepo(db, deps.ids), week: w.Week}
	mode := sandtable.NewService(rules, repo, deps.accounts, deps.teams, deps.assets, deps.mailbox, deps.catalog.EncounterCatalog, seasonTime.now)
	worldProbe := os.Getenv("SANGUO_TEST_BI_SANDTABLE") == "1"
	if worldProbe {
		world, err := operations.NewWorldAnalytics(db, deps.configDir)
		if err != nil {
			t.Fatal(err)
		}
		mode.WithWorldAnalytics(world)
	}
	harness := deps.handler(t, sandtable.NewHandler(mode))
	roles := make([]deliverySeasonRole, 10)
	for i := range roles {
		c, login, card := createDeliveryRole(t, base, 1001, "sandrun")
		roles[i] = deliverySeasonRole{c, login, card}
		roster := []int{6401}
		if i == 0 || afterStart != nil && i < 3 {
			roster = []int{6101, 6201, 6301, 6401, 6102, 6202}
		}
		seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
		if i > 0 && afterStart == nil {
			// Keep the dedicated base-assault fixture's target at its starting hero strength.
			updated, err := db.ExecContext(ctx, `UPDATE player_generals
				SET level=1,star=1,cultivation=0,passive_lv=1,ult_lv=1
				WHERE server_id=? AND player_id=?`, card.Role.ServerID, card.RoleID)
			checkFixtureRows(t, updated, err, 1)
		}
		saveDeliveryFormation(t, c, "sandtable-fixture-lineup", len(roster), 6401)
		copyDeliveryConflictFormation(t, c, formation.Sandtable, len(roster), "sandtable-fixture-preset")
	}
	naturalAt := clock.Now()
	natural := runDeliverySandtable(t, roles[0].route, sandtable.Command{Action: "status"})
	naturalForecast := runDeliverySandtable(t, roles[0].route, sandtable.Command{Action: "forecast"})
	if natural.Window.Week != rules.Window(naturalAt).Week || len(naturalForecast.Forecast) == 0 {
		t.Fatalf("natural-clock routing gave unexpected phase=%s week=%d", natural.Phase, natural.Window.Week)
	}
	if !naturalAt.Before(natural.Window.Close) {
		cmd := sandtable.Command{Action: "register", RequestID: "sandtable-natural-closed"}
		roles[0].route.post("sandtable.command", cmd).decode(t, http.StatusConflict, 47009, nil)
		t.Logf("sandtable natural Shanghai %s: status/forecast HTTP 200/0 phase=%s, signup closed HTTP 409/47009",
			naturalAt.Format(time.RFC3339), natural.Phase)
	}

	for _, role := range roles {
		c := role.use(harness)
		signup := sandtable.Command{Action: "register", RequestID: "sandtable-test-signup"}
		joined := runDeliverySandtable(t, c, signup)
		replay := runDeliverySandtable(t, c, signup)
		if !joined.Registered || joined.Phase != sandtable.Registration || joined.Window.Week != w.Week || !reflect.DeepEqual(joined, replay) {
			t.Fatalf("sandtable signup or duplicate disagrees for role %d", role.card.Role.RoleID)
		}
	}
	if worldProbe {
		freshKey := sandtable.Command{Action: "register", RequestID: "sandtable-biworld-formation-reregister"}
		if renewed := runDeliverySandtable(t, roles[0].use(harness), freshKey); !renewed.Registered {
			t.Fatal("sandtable re-registering the same season should preserve signup")
		}
		verifyDeliveryWorldSandtableSignup(t, base, seasonTime.now(), w.Week, 0)
	}
	t.Logf("sandtable injected time %s: %d authentic HTTP 200/0 signups and identical retries for week=%d",
		seasonTime.now().Format(time.RFC3339), len(roles), w.Week)
	seasonTime.set(w.Start)
	if err := mode.Tick(ctx, 1001, seasonTime.now()); err != nil {
		t.Fatal(err)
	}
	if worldProbe {
		verifyDeliveryWorldSandtableSignup(t, base, w.Open.Add(time.Hour), w.Week, 1)
	}
	actor := roles[0].use(harness)
	status := runDeliverySandtable(t, actor, sandtable.Command{Action: "status"})
	mapKey := sandtable.MapKey{Server: 1001, Week: w.Week, Number: status.Shard}
	state, err := repo.Map(ctx, mapKey)
	if err != nil {
		t.Fatal(err)
	}
	repo.mapID = state.ID
	humans, ai := 0, 0
	for _, seat := range state.Seats {
		if seat.AI > 0 {
			ai++
		} else if seat.Role.RoleID > 0 {
			humans++
		}
	}
	if status.Phase != sandtable.Frontier || status.Shard != 1 || status.Player == nil || status.Player.Grain != 300 ||
		len(status.Nodes) != sandtable.NodeCount || humans != 10 || ai != 90 {
		t.Fatalf("sandtable start snapshot phase=%s shard=%d nodes=%d humans=%d AI=%d", status.Phase, status.Shard, len(status.Nodes), humans, ai)
	}
	t.Logf("sandtable start %s: shard=%d, nodes=%d valid HTTP fields, SQL seats=%d human/%d AI",
		seasonTime.now().Format(time.RFC3339), status.Shard, len(status.Nodes), humans, ai)
	if afterStart != nil {
		afterStart(deliverySandtableRun{ctx, rules, seasonTime, mode, repo, mapKey, harness, roles})
		return
	}
	t.Log("base assault fixture kept nine defender heroes untrained while retaining their formal season entry level")

	var victim deliverySeasonRole
	var victimStart *sandtable.Seat
	var route sandtable.Result
	for _, candidate := range roles[1:] {
		view := runDeliverySandtable(t, candidate.use(harness), sandtable.Command{Action: "status"})
		if view.Player == nil || view.Player.Base == 0 {
			t.Fatal("candidate was not placed on the same shard")
		}
		preview := runDeliverySandtable(t, actor, sandtable.Command{Action: "route", Team: 1, Node: int(view.Player.Base)})
		if len(preview.Route) > 0 && (victimStart == nil || preview.TravelSeconds < route.TravelSeconds) {
			victim, victimStart, route = candidate, view.Player, preview
		}
	}
	if victimStart == nil || route.Route[len(route.Route)-1] != victimStart.Base || route.GrainCost != 10*int64(len(route.Route)) {
		t.Fatalf("sandtable path search failed to find an assault route: %+v", route.Route)
	}
	scout := sandtable.Command{Action: "scout", Team: 1, Node: int(route.Route[0]), RequestID: "sandtable-test-scout"}
	scouted := runDeliverySandtable(t, actor, scout)
	if scouted.Player == nil || scouted.Player.Grain != 295 || scouted.Player.Scouted != route.Route[0] {
		t.Fatalf("sandtable scout did not consume 5 grain and save observation")
	}
	march := sandtable.Command{Action: "march", Team: 1, Node: int(victimStart.Base), RequestID: "sandtable-test-march"}
	dispatched := runDeliverySandtable(t, actor, march)
	retry := runDeliverySandtable(t, actor, march)
	if !reflect.DeepEqual(dispatched, retry) || !slices.Equal(dispatched.Route, route.Route) ||
		dispatched.Player == nil || dispatched.Player.Grain != scouted.Player.Grain-route.GrainCost ||
		dispatched.Player.Teams[0].Arrival <= w.Start.Unix() {
		t.Fatal("sandtable march did not freeze its route and charge grain once")
	}
	t.Logf("sandtable route/scout/march HTTP 200/0: nodes=%v travel=%ds grain=%d; scout charged 5, march and retry shared one charge",
		route.Route, route.TravelSeconds, route.GrainCost)
	// Each neutral occupation may add a 10-second channel to the travel estimate.
	seasonTime.set(w.Start.Add(time.Duration(route.TravelSeconds+10*len(route.Route)+1) * time.Second))
	if err := mode.Tick(ctx, 1001, seasonTime.now()); err != nil {
		t.Fatal(err)
	}
	exiled := runDeliverySandtable(t, victim.use(harness), sandtable.Command{Action: "status"})
	if exiled.Player == nil || exiled.Player.Exiles != 1 || exiled.Player.Base == victimStart.Base ||
		exiled.Player.Eliminated || exiled.Player.ShieldUntil <= seasonTime.now().Unix() {
		t.Fatalf("sandtable assault did not trigger an actual exile: old base=%d new state=%+v", victimStart.Base, exiled.Player)
	}
	t.Logf("sandtable PvP assault: role=%d base %d→%d, first exile used with active 30min protection",
		victim.card.Role.RoleID, victimStart.Base, exiled.Player.Base)
	page := runDeliverySandtable(t, actor, sandtable.Command{Action: "reports"})
	if page.Reports == nil {
		t.Fatal("sandtable report index missing")
	}
	at := slices.IndexFunc(page.Reports.Entries, func(row sandtable.ReportSummary) bool {
		return row.Node == victimStart.Base && row.WinnerSide == 0 && row.Attacker == uint8(status.Seat)
	})
	if at < 0 {
		t.Fatal("sandtable report index did not include the won base assault")
	}
	reportID := page.Reports.Entries[at].ID
	roles[0].route = reloginTutorialRole(t, roles[0].route, roles[0].login, roles[0].card)
	actor = roles[0].use(harness)
	report := runDeliverySandtable(t, actor, sandtable.Command{Action: "report", ReportID: reportID})
	if report.Report == nil || report.Report.ID != reportID || report.Report.Replay.WinnerSide != 0 ||
		report.Report.Replay.TotalTicks <= 0 || len(report.Report.Replay.Events) == 0 {
		t.Fatalf("sandtable report %d failed recovery through a fresh session", reportID)
	}
	t.Logf("sandtable battle report index/detail HTTP 200/0 after relogin: report=%d ticks=%d", reportID, report.Report.Replay.TotalTicks)
	checkDeliverySandtableTacticAndSettlement(t, ctx, w, mapKey, repo, mode, seasonTime, roles[0], actor)
	if afterAwards != nil {
		afterAwards(deliverySandtableRun{ctx: ctx, rules: rules, clock: seasonTime, service: mode,
			repo: repo, key: mapKey, harness: harness, roles: roles})
	}
}

func checkDeliverySandtableTacticAndSettlement(t *testing.T, ctx context.Context, w sandtable.Window, key sandtable.MapKey,
	repo *deliverySandtableClockRepo, mode *sandtable.Service, at *deliverySeasonClock, role deliverySeasonRole, c deliveryRequestClient) {
	t.Helper()
	view := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	forest := slices.IndexFunc(view.Nodes, func(node sandtable.ViewNode) bool {
		return node.Kind == sandtable.Forest && node.FloodUntil == 0 && node.FireUntil == 0
	})
	if forest < 0 || view.Player == nil {
		t.Fatal("sandtable generated no flammable forest target")
	}
	fire := sandtable.Command{Action: "tactic", Team: 1, Node: int(view.Nodes[forest].ID), Tactic: "fire", RequestID: "sandtable-test-fire"}
	if view.Player.Tokens < 2 {
		c.post("sandtable.command", fire).decode(t, http.StatusConflict, 47009, nil)
		err := repo.Within(ctx, func(tx context.Context) error {
			state, err := repo.Map(tx, key)
			if err != nil {
				return err
			}
			seat := &state.Seats[view.Seat-1]
			if state.ID != repo.mapID || seat.Role != role.card.Role {
				return sandtable.ErrConflict
			}
			seat.Tokens = 2
			return repo.SaveMap(tx, state)
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("sandtable fire HTTP 409/47009 with insufficient tokens; seeded only the new map's actor to 2 tokens")
		view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	}
	fired := runDeliverySandtable(t, c, fire)
	if fired.Player == nil || fired.Player.Tokens != view.Player.Tokens-2 || !reflect.DeepEqual(fired, runDeliverySandtable(t, c, fire)) {
		t.Fatal("sandtable fire and its retry must consume exactly two tokens")
	}
	view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if view.Nodes[forest].FireUntil-at.now().Unix() != 900 {
		t.Fatalf("sandtable fire effect expiry=%d, want %d", view.Nodes[forest].FireUntil, at.now().Unix()+900)
	}
	t.Logf("sandtable fire HTTP 200/0 and identical retry: forest=%d, flame duration=900 seconds, 2 tokens consumed", fire.Node)

	advance := func(target time.Time) {
		t.Helper()
		at.set(target)
		for step := 0; step < 180; step++ {
			if err := mode.Tick(ctx, key.Server, target); err != nil {
				t.Fatalf("sandtable Tick at %s: %v", target, err)
			}
			state, err := repo.Map(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			if state.Settled || state.Now >= target.Unix() {
				t.Logf("sandtable persisted simulated time %s, settled=%t, %d batch advances", target.Format(time.RFC3339), state.Settled, step+1)
				return
			}
		}
		t.Fatalf("sandtable did not catch up to %s in 180 batches", target)
	}
	for _, stage := range []struct {
		hour  int
		phase sandtable.Phase
	}{{24, sandtable.OddAbandoned}, {34, sandtable.OuterAbandoned}, {48, sandtable.LastLife}, {58, sandtable.FinalRush}, {60, sandtable.Finished}} {
		advance(w.Start.Add(time.Duration(stage.hour) * time.Hour))
		view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
		if view.Phase != stage.phase || view.Player == nil {
			t.Fatalf("sandtable hour %d persisted phase=%s, want %s", stage.hour, view.Phase, stage.phase)
		}
	}
	index := slices.IndexFunc(view.Standings, func(row sandtable.Standing) bool { return row.RoleID == role.card.Role.RoleID })
	if index < 0 || view.Standings[index].Rank != index+1 || view.Standings[index].Score <= 0 {
		t.Fatal("sandtable simulated close did not persist the active player's ranking")
	}
	advance(w.End)
	registered := runDeliverySandtable(t, c, sandtable.Command{Action: "rank"})
	if !reflect.DeepEqual(registered.Standings, view.Standings) {
		t.Fatal("sandtable rankings changed after ending and replaying the scheduled job")
	}
	letter := findDeliveryImperialMail(t, role.route, "九州沙盘赛季排名奖励")
	if len(letter.Grants) != 2 || letter.Grants[0].Asset != "sandtable_merit" || letter.Grants[0].Amount <= 0 ||
		letter.Grants[1].Asset != "merit_badge" || letter.Grants[1].Amount <= 0 {
		t.Fatalf("sandtable rank grants differ from the configured assets: %+v", letter.Grants)
	}
	claimDeliveryImperialMail(t, role.route, letter.Subject, mail.CategoryRankReward, letter.Grants)
	t.Logf("sandtable 60-hour season finalized, rank=%d score=%d rewards=%+v delivered and claimed once",
		view.Standings[index].Rank, view.Standings[index].Score, letter.Grants)
}

func runDeliverySandtable(t *testing.T, c deliveryRequestClient, cmd sandtable.Command) sandtable.Result {
	t.Helper()
	var result sandtable.Result
	resp := c.post("sandtable.command", cmd)
	if resp.status != http.StatusOK || resp.Code != 0 {
		t.Logf("sandtable action=%s team=%d node=%d request=%s", cmd.Action, cmd.Team, cmd.Node, cmd.RequestID)
	}
	resp.decode(t, http.StatusOK, 0, &result)
	return result
}
