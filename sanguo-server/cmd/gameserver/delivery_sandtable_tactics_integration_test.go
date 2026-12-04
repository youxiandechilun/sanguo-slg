package main

import (
	"context"
	"database/sql"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/sandtable"
)

func TestRealSandtableSupplyCut(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		actor := run.roles[0].use(run.harness)
		att := runDeliverySandtable(t, actor, sandtable.Command{Action: "status"})
		victim := run.roles[1].use(run.harness)
		before := runDeliverySandtable(t, victim, sandtable.Command{Action: "status"})
		const supply, outpost, base, approach = 101, 102, 152, 153
		stageDeliverySandtableTactics(t, run, func(state *sandtable.ShardState) {
			defender := &state.Seats[before.Seat-1]
			state.Nodes[defender.Base-1] = sandtable.NodeState{}
			defender.Base, defender.VirtualBase = base, true
			for _, node := range []uint8{base, supply, outpost} {
				state.Nodes[node-1] = sandtable.NodeState{Owner: uint8(before.Seat), CapturedAt: state.Start}
			}
			state.Nodes[outpost-1].Camp = true
			defender.Teams[0].Position, defender.Teams[0].LastSafe, defender.Teams[0].Connected = outpost, outpost, true
			state.Nodes[approach-1] = sandtable.NodeState{Owner: uint8(att.Seat), CapturedAt: state.Start}
			army := &state.Seats[att.Seat-1].Teams[0]
			army.Position, army.LastSafe, army.Connected = approach, approach, false
		})
		t.Logf("isolated topology fixture: defender virtual base=%d, owned supply=%d and camp=%d, attacker staged at neighboring node=%d",
			base, supply, outpost, approach)
		connected := runDeliverySandtable(t, victim, sandtable.Command{Action: "status"})
		if !connected.Player.Teams[0].Connected || connected.Player.Teams[0].CutUntil != 0 ||
			connected.Nodes[supply-1].Owner != uint8(connected.Seat) {
			t.Fatal("the first actual march did not create the supply line")
		}
		direct := sandtable.Command{Action: "tactic", Tactic: "cut_supply", Team: 1, Node: int(supply), RequestID: "supply-direct-rejected"}
		actor.post("sandtable.command", direct).decode(t, http.StatusConflict, 47009, nil)
		att = runDeliverySandtable(t, actor, sandtable.Command{Action: "status"})
		marchDeliveryTacticalArmy(t, run, actor, supply, "supply-capture-cut")
		disconnected := runDeliverySandtable(t, victim, sandtable.Command{Action: "status"})
		attack := runDeliverySandtable(t, actor, sandtable.Command{Action: "status"})
		cut := disconnected.Player.Teams[0]
		captured := readDeliveryTacticalMap(t, run).Nodes[supply-1]
		if cut.Connected || cut.CutUntil != captured.CapturedAt+900 ||
			cut.CutUntil <= run.clock.now().Unix() || cut.Position != outpost || disconnected.Player.Base != connected.Player.Base ||
			disconnected.Nodes[supply-1].Owner != uint8(att.Seat) || attack.Player.Tokens != att.Player.Tokens || attack.Player.Score-att.Player.Score < 20 {
			t.Fatalf("actual supply capture did not disconnect the garrison: node=%d sameBase=%t connected=%t cut=%d score=%d→%d",
				supply, disconnected.Player.Base == connected.Player.Base, cut.Connected, cut.CutUntil, att.Player.Score, attack.Player.Score)
		}
		resupply := sandtable.Command{Action: "resupply", Team: 1, RequestID: "supply-disconnected-resupply"}
		victim.post("sandtable.command", resupply).decode(t, http.StatusConflict, 47009, nil)
		identity := run.roles[1]
		identity.route = reloginTutorialRole(t, identity.route, identity.login, identity.card)
		restored := runDeliverySandtable(t, identity.use(run.harness), sandtable.Command{Action: "status"})
		if restored.Player.Teams[0].Connected || restored.Player.Teams[0].CutUntil != cut.CutUntil {
			t.Fatal("supply effects did not restore after relogin")
		}
		marchDeliveryTacticalArmy(t, run, actor, approach, "supply-attacker-withdrawal")
		victim = identity.use(run.harness)
		marchDeliveryTacticalArmy(t, run, victim, supply, "supply-defender-recapture")
		regained := runDeliverySandtable(t, victim, sandtable.Command{Action: "status"})
		if !regained.Player.Teams[0].Connected || regained.Player.Teams[0].CutUntil != 0 || regained.Nodes[supply-1].Owner != uint8(regained.Seat) {
			t.Fatal("recapturing the supply point did not restore the route")
		}
		resupply.RequestID = "supply-connected-resupply"
		resupplied := runDeliverySandtable(t, victim, resupply)
		if resupplied.Player.Grain >= regained.Player.Grain || resupplied.Player.Teams[0].RestoreAfter <= run.clock.now().Unix() ||
			!reflect.DeepEqual(resupplied, runDeliverySandtable(t, victim, resupply)) {
			t.Fatal("connected supply point did not restore normal resupply or charge grain exactly once")
		}
		t.Logf("week=%d defender=%d held a connected route from base %d to outpost %d through supply %d; attacker=%d took the supply, cut duration=900s, gained %d score, consumed zero tokens, defender resupply=409/47009 and cut restored; recapture cleared the cut and resupply charged grain once",
			run.key.Week, identity.card.RoleID, connected.Player.Base, outpost, supply,
			run.roles[0].card.RoleID, attack.Player.Score-att.Player.Score)
	})
}

func TestRealSandtableBanditAndWeatherTactics(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		player := run.roles[0]
		c := player.use(run.harness)
		before := player.route.balances(t)[inventory.SandtableMerit]
		start := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
		const supply, firstForest, secondForest, base = 101, 102, 152, 153
		stageDeliverySandtableTactics(t, run, func(state *sandtable.ShardState) {
			seat := &state.Seats[start.Seat-1]
			state.Nodes[seat.Base-1] = sandtable.NodeState{}
			seat.Base, seat.VirtualBase = base, true
			for _, node := range []uint8{base, supply} {
				state.Nodes[node-1] = sandtable.NodeState{Owner: uint8(start.Seat), CapturedAt: state.Start}
			}
			seat.Teams[0].Position, seat.Teams[0].LastSafe, seat.Teams[0].Connected = supply, supply, true
			state.Nodes[firstForest-1] = sandtable.NodeState{Bandit: 1}
			state.Nodes[secondForest-1] = sandtable.NodeState{Bandit: 2}
		})
		t.Logf("isolated encounter fixture: actor staged at supply=%d with tier-1 and tier-2 bandits in adjacent forests=%d/%d and zero starting tokens",
			supply, firstForest, secondForest)
		marchDeliveryTacticalArmy(t, run, c, firstForest, "tactical-raider")
		marchDeliveryTacticalArmy(t, run, c, secondForest, "tactical-veteran")
		page := runDeliverySandtable(t, c, sandtable.Command{Action: "reports"})
		actual := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
		var issued, tokens int64
		var reportID int64
		var reportCount int
		for _, row := range page.Reports.Entries {
			if row.Bandit == 0 || row.Attacker != uint8(actual.Seat) || row.WinnerSide != 0 {
				continue
			}
			report := runDeliverySandtable(t, c, sandtable.Command{Action: "report", ReportID: row.ID}).Report
			if report == nil || report.Replay.WinnerSide != 0 || report.Replay.TotalTicks <= 0 || report.Merit != 5 || report.Tokens <= 0 ||
				report.Score <= 0 || report.Grain <= 0 {
				t.Fatalf("bandit battle %d missing genuine replay and drops: %+v", row.ID, report)
			}
			t.Logf("bandit report=%d node=%d tier=%d ticks=%d grain=%d tokens=%d merit=%d score=%d",
				row.ID, report.Node, report.Bandit, report.Replay.TotalTicks, report.Grain, report.Tokens, report.Merit, report.Score)
			issued += report.Merit
			tokens += report.Tokens
			reportID = row.ID
			reportCount++
		}
		if reportCount == 0 || actual.Player.Tokens < 3 || actual.Player.Tokens != tokens ||
			player.route.balances(t)[inventory.SandtableMerit] != before+issued {
			t.Fatalf("real bandit drops differ from receipts: wins=%d tokens=%d/%d merit=%d", reportCount, actual.Player.Tokens, tokens, issued)
		}
		advanceDeliveryTacticalTime(t, run, run.clock.now())
		if player.route.balances(t)[inventory.SandtableMerit] != before+issued {
			t.Fatal("scheduler replay caused duplicate bandit merit")
		}
		checkDeliveryBanditLedger(t, db, player, issued, reportCount)
		player.route = reloginTutorialRole(t, player.route, player.login, player.card)
		c = player.use(run.harness)
		if restored := runDeliverySandtable(t, c, sandtable.Command{Action: "report", ReportID: reportID}); restored.Report == nil || restored.Report.ID != reportID {
			t.Fatal("real bandit report was lost after sign-in")
		}
		checkDeliveryFogAmbush(t, run, c)
		checkDeliveryWindFire(t, run, c)
	})
}

func TestRealSandtableFloodTactics(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		playDeliverySandtableFlood(t, run)
	})
}

func playDeliverySandtableFlood(t *testing.T, run deliverySandtableRun) {
	t.Helper()
	player := run.roles[0]
	c := player.use(run.harness)
	initial := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	const base, dam, town, camp, forest = 102, 103, 104, 105, 106
	stageDeliverySandtableTactics(t, run, func(state *sandtable.ShardState) {
		seat := &state.Seats[initial.Seat-1]
		state.Nodes[seat.Base-1] = sandtable.NodeState{}
		seat.Base, seat.VirtualBase = base, true
		for _, node := range []uint8{base, dam} {
			state.Nodes[node-1] = sandtable.NodeState{Owner: uint8(initial.Seat), CapturedAt: state.Start}
		}
		seat.Teams[0].Position, seat.Teams[0].LastSafe, seat.Teams[0].Connected = dam, dam, true
		state.Nodes[town-1] = sandtable.NodeState{Bandit: 1}
		state.Nodes[camp-1] = sandtable.NodeState{Bandit: 2}
		state.Nodes[forest-1] = sandtable.NodeState{Bandit: 2}
	})
	for _, stop := range []struct {
		id   uint8
		name string
	}{{town, "flood-town"}, {camp, "flood-supply"}, {forest, "flood-forest"}, {camp, "flood-return-to-supply"}} {
		marchDeliveryTacticalArmy(t, run, c, stop.id, stop.name)
	}
	flood := sandtable.Command{Action: "tactic", Tactic: "flood", Team: 1, Node: dam, RequestID: "flood-charge-denied"}
	c.post("sandtable.command", flood).decode(t, http.StatusConflict, 47009, nil)
	build := runDeliverySandtable(t, c, sandtable.Command{Action: "build_camp", Team: 1, Node: camp, RequestID: "flood-build-camp"})
	if !build.Player.Teams[0].PendingCamp {
		t.Fatal("downstream camp channel did not start")
	}
	advanceDeliveryTacticalTime(t, run, initial.Window.Start.Add(30*time.Minute+time.Second))
	before := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if !before.Nodes[camp-1].Camp || before.Player.Tokens != 5 {
		t.Fatal("expected the camp to complete and all five tokens to come from actual battles")
	}
	fire := sandtable.Command{Action: "tactic", Tactic: "fire", Team: 1, Node: forest, RequestID: "flood-ignite-downstream"}
	runDeliverySandtable(t, c, fire)
	burning := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if burning.Nodes[forest-1].FireUntil <= run.clock.now().Unix() || burning.Player.Tokens != 3 {
		t.Fatal("downstream forest did not burn before the controlled flood")
	}
	probe := sandtable.Command{Action: "route", Team: 1, Node: town}
	dry := runDeliverySandtable(t, c, probe)
	flood.RequestID = "flood-charged-dam"
	out := runDeliverySandtable(t, c, flood)
	wet := runDeliverySandtable(t, c, probe)
	after := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if after.Nodes[camp-1].Camp || after.Nodes[forest-1].FireUntil != 0 || after.Player.Tokens != 0 ||
		wet.TravelSeconds <= dry.TravelSeconds || !reflect.DeepEqual(out, runDeliverySandtable(t, c, flood)) {
		t.Fatalf("flood did not clear fire and the unsheltered camp or slow marching: dry=%ds wet=%ds", dry.TravelSeconds, wet.TravelSeconds)
	}
	for _, id := range run.rules.Flood[dam-1] {
		if after.Nodes[id-1].FloodUntil != run.clock.now().Unix()+900 {
			t.Fatalf("downstream node %d lacks the 900-second scheduled flood", id)
		}
	}
	if len(run.rules.Flood[dam-1]) == 0 {
		t.Fatal("configured dam is missing its downstream nodes")
	}
	t.Logf("dam=%d rejected before charge, then flooded %v for 900s; extinguished forest=%d, destroyed unguarded camp=%d, route=%ds→%ds, spent 3 combat-earned tokens once",
		dam, run.rules.Flood[dam-1], forest, camp, dry.TravelSeconds, wet.TravelSeconds)
}

func checkDeliveryBanditLedger(t *testing.T, db *sql.DB, role deliverySeasonRole, amount int64, count int) {
	t.Helper()
	var rows int
	var total int64
	err := db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(delta),0) FROM currency_ledger
		WHERE server_id=? AND origin_server_id=? AND player_id=? AND currency_type=? AND reason='sandtable.bandit'`,
		role.card.Role.ServerID, role.card.OriginServerID, role.card.RoleID, inventory.SandtableMerit).Scan(&rows, &total)
	if err != nil || rows != count || total != amount {
		t.Fatalf("bandit SQL payouts rows=%d amount=%d, expected %d/%d: %v", rows, total, count, amount, err)
	}
}

func checkDeliveryFogAmbush(t *testing.T, run deliverySandtableRun, c deliveryRequestClient) {
	t.Helper()
	view := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if view.Forecast[0].Weather != "fog" {
		t.Fatalf("expected a natural fog window while still near match start: %s", view.Forecast[0].Weather)
	}
	var forest uint8
	best := sandtable.NodeCount
	current := view.Player.Teams[0].Position
	for _, node := range view.Nodes {
		if node.Kind != sandtable.Forest || node.Owner != 0 && node.Owner != uint8(view.Seat) {
			continue
		}
		if node.ID == current {
			forest = node.ID
			break
		}
		path := deliveryTacticalPath(run, current, node.ID)
		if path.Len > 0 && path.Len < best {
			forest, best = node.ID, path.Len
		}
	}
	if forest == 0 {
		t.Fatal("no natural forest for the fog ambush")
	}
	if forest != current {
		marchDeliveryTacticalArmy(t, run, c, forest, "tactical-fog-forest")
	}
	view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	cmd := sandtable.Command{Action: "tactic", Tactic: "ambush", Team: 1, Node: int(forest), RequestID: "tactical-fog-ambush"}
	ambush := runDeliverySandtable(t, c, cmd)
	node := readDeliveryTacticalMap(t, run).Nodes[forest-1]
	if ambush.Player.Tokens != view.Player.Tokens-1 || node.AmbushBy != uint8(view.Seat) || node.AmbushTeam != 1 ||
		node.AmbushUntil != run.clock.now().Unix()+900 || !reflect.DeepEqual(ambush, runDeliverySandtable(t, c, cmd)) {
		t.Fatal("public fog ambush did not persist its hidden forest effect and debit exactly one token")
	}
	t.Logf("forecast fog: stationary team in forest=%d set ambush for 900s and consumed one combat-earned token", forest)
}

func checkDeliveryWindFire(t *testing.T, run deliverySandtableRun, c deliveryRequestClient) {
	t.Helper()
	forecast := runDeliverySandtable(t, c, sandtable.Command{Action: "forecast"})
	i := slices.IndexFunc(forecast.Forecast, func(row sandtable.WeatherWindow) bool { return row.Weather == "southeast_wind" })
	if i < 0 {
		t.Fatal("24-hour forecast omitted the next southeast wind window")
	}
	advanceDeliveryTacticalTime(t, run, forecast.Forecast[i].From.Add(time.Second))
	view := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if view.Forecast[0].Weather != "southeast_wind" {
		t.Fatal("southeast wind forecast did not match the scheduled time")
	}
	var from, downstream, camp uint8
	army := view.Player.Teams[0]
	if army.Arrival != 0 || view.Player.Tokens < 2 {
		t.Fatal("wind-test team is unavailable for the token-funded fire action")
	}
	best := sandtable.NodeCount
	for _, spot := range view.Nodes {
		if spot.Kind != sandtable.Supply && spot.Kind != sandtable.Town && spot.Kind != sandtable.Pass ||
			spot.FloodUntil != 0 || spot.FireUntil != 0 || spot.Owner != 0 && spot.Owner != uint8(view.Seat) {
			continue
		}
		distance := deliveryTacticalPath(run, army.Position, spot.ID).Len
		if distance == 0 && army.Position != spot.ID || distance >= best {
			continue
		}
		for _, forest := range view.Nodes {
			if forest.Kind != sandtable.Forest || forest.FireUntil != 0 || forest.FloodUntil != 0 ||
				deliveryTacticalPath(run, spot.ID, forest.ID).Len != 1 {
				continue
			}
			projection := (spot.X - forest.X) + (forest.Y - spot.Y)
			if projection > 0 {
				from, downstream = spot.ID, forest.ID
			} else if projection < 0 {
				from, downstream = forest.ID, spot.ID
			} else {
				continue
			}
			camp, best = spot.ID, distance
			break
		}
	}
	if from == 0 {
		t.Fatal("no legal connected camp location with a forest on the southeast wind axis")
	}
	if army.Position != camp {
		marchDeliveryTacticalArmy(t, run, c, camp, "tactical-wind-camp-march")
	}
	view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if !view.Nodes[camp-1].Camp {
		result := runDeliverySandtable(t, c, sandtable.Command{Action: "build_camp", Team: 1, Node: int(camp), RequestID: "tactical-wind-build-camp"})
		if !result.Player.Teams[0].PendingCamp {
			t.Fatalf("camp build at %d did not start its channel", camp)
		}
		advanceDeliveryTacticalTime(t, run, time.Unix(result.Player.Teams[0].Arrival+1, 0))
		view = runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	}
	if !view.Nodes[camp-1].Camp || view.Forecast[0].Weather != "southeast_wind" {
		t.Fatal("the wind test camp did not complete in the forecast window")
	}
	cmd := sandtable.Command{Action: "tactic", Tactic: "fire", Team: 1, Node: int(from), RequestID: "tactical-southeast-fire"}
	fire := runDeliverySandtable(t, c, cmd)
	result := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	var spread []uint8
	for _, tile := range result.Nodes {
		if tile.ID != from && tile.FireUntil == run.clock.now().Unix()+900 && view.Nodes[tile.ID-1].FireUntil != tile.FireUntil {
			spread = append(spread, tile.ID)
		}
	}
	if result.Nodes[from-1].FireUntil != run.clock.now().Unix()+900 || !slices.Contains(spread, downstream) || len(spread) > 2 ||
		fire.Player.Tokens != view.Player.Tokens-2 || !reflect.DeepEqual(fire, runDeliverySandtable(t, c, cmd)) {
		t.Fatalf("southeast wind failed to propagate fire from %d to its downwind forest; candidate=%d actual=%v", from, downstream, spread)
	}
	t.Logf("forecast southeast wind at %s: constructed camp %d made fire propagation possible; fire at %d spread to %v for 900s, consumed two combat-earned tokens, same request returned identical receipt",
		run.clock.now().Format(time.RFC3339), camp, from, spread)
}

func deliveryTacticalPath(run deliverySandtableRun, from, to uint8) sandtable.Route {
	var costs [sandtable.NodeCount]int
	var blocked [sandtable.NodeCount]bool
	for i, node := range run.rules.Nodes {
		costs[i] = 45
		blocked[i] = node.Kind == sandtable.Throne
	}
	route, _ := run.rules.Graph.Travel(from, to, &costs, &blocked, 10)
	return route
}

// stageDeliverySandtableTactics sets up only the newly created, registered map.
// The production scheduler resolves all actions, battles, effects, loot and receipts.
func stageDeliverySandtableTactics(t *testing.T, run deliverySandtableRun, arrange func(*sandtable.ShardState)) {
	t.Helper()
	err := run.repo.Within(run.ctx, func(ctx context.Context) error {
		state, err := run.repo.Map(ctx, run.key)
		if err != nil {
			return err
		}
		if state.ID != run.repo.mapID || state.Week != run.key.Week || state.Now != state.Start || state.Settled {
			return sandtable.ErrConflict
		}
		arrange(state)
		// Keep external AI movement and randomized bandit replenishment clear of this short scenario.
		state.NextAI = state.Start + 6*3600
		state.NextBandits = state.NextAI
		return run.repo.SaveMap(ctx, state)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readDeliveryTacticalMap(t *testing.T, run deliverySandtableRun) *sandtable.ShardState {
	t.Helper()
	state, err := run.repo.Map(run.ctx, run.key)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func marchDeliveryTacticalArmy(t *testing.T, run deliverySandtableRun, c deliveryRequestClient, dest uint8, id string) {
	t.Helper()
	cmd := sandtable.Command{Action: "march", Team: 1, Node: int(dest), RequestID: id}
	result := runDeliverySandtable(t, c, cmd)
	if len(result.Route) == 0 || result.Route[len(result.Route)-1] != dest ||
		!reflect.DeepEqual(result, runDeliverySandtable(t, c, cmd)) {
		t.Fatalf("march to %d did not persist the actual route", dest)
	}
	advanceDeliveryTacticalTime(t, run, run.clock.now().Add(time.Duration(result.TravelSeconds+10*len(result.Route)+1)*time.Second))
	view := runDeliverySandtable(t, c, sandtable.Command{Action: "status"})
	if view.Player.Teams[0].Position != dest || view.Player.Teams[0].Arrival != 0 {
		t.Fatalf("march to %d stopped at %d, route=%v", dest, view.Player.Teams[0].Position, result.Route)
	}
}

func advanceDeliveryTacticalTime(t *testing.T, run deliverySandtableRun, target time.Time) {
	t.Helper()
	run.clock.set(target)
	for range 24 {
		if err := run.service.Tick(run.ctx, run.key.Server, target); err != nil {
			t.Fatal(err)
		}
		if readDeliveryTacticalMap(t, run).Now >= target.Unix() {
			return
		}
	}
	t.Fatalf("map did not advance through the scheduled events by %s", target.Format(time.RFC3339))
}
