package sandtable

import (
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func TestSeasonShanghaiBoundariesAndAITiers(t *testing.T) {
	r := testRules(t)
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, clock.Location())
	w := r.Window(now)
	for _, tt := range []struct {
		offset time.Duration
		phase  Phase
	}{
		{0, Registration}, {33*time.Hour + 55*time.Minute, Preparing}, {34 * time.Hour, Frontier},
		{58 * time.Hour, OddAbandoned}, {68 * time.Hour, OuterAbandoned}, {82 * time.Hour, LastLife}, {92 * time.Hour, FinalRush}, {94 * time.Hour, Finished},
	} {
		if got := r.phaseAt(w, now.Add(tt.offset)); got != tt.phase {
			t.Errorf("at %s: got %q want %q", tt.offset, got, tt.phase)
		}
	}
	if got := r.aiCounts(90); got != ([4]int{41, 32, 14, 3}) {
		t.Fatalf("90-bot capped allocation: %v", got)
	}
	if got := r.aiCounts(20); got != ([4]int{9, 7, 3, 1}) {
		t.Fatalf("20-bot allocation: %v", got)
	}
	if len(r.forecast(now)) != 8 || r.forecast(now)[7].Until.Sub(now) != 24*time.Hour {
		t.Fatalf("weather forecast missing 24 hours")
	}
}

func testFighter(hp float64, skill int) Fighter {
	var stats battle.StatBlock
	stats[battle.StatHP] = hp
	return Fighter{Unit: battle.SquadUnit{UnitID: "g:test", StratagemID: skill, StratagemLevel: 1, Stats: stats}, HP: int64(hp)}
}

func TestSupplyInterruptionWindowAndReconnection(t *testing.T) {
	r := testRules(t)
	r.Graph = Graph{}
	for _, edge := range [][2]int{{1, 2}, {2, 4}, {1, 3}, {3, 4}} {
		if err := r.Graph.add(edge[0], edge[1]); err != nil {
			t.Fatal(err)
		}
	}
	s := Service{rules: r}
	state := &ShardState{Start: 100, End: 10000}
	state.Seats[0].Base = 5
	state.Seats[1].Base = 1
	state.Seats[1].Teams[0] = Army{Position: 4, Connected: true, Units: []Fighter{testFighter(100, 0)}}
	for i := 0; i < 4; i++ {
		state.Nodes[i].Owner = 2
	}
	state.Nodes[1].Owner = 1
	if s.refreshSupply(state, 1, 2, 110) || state.Seats[1].Teams[0].CutUntil != 0 {
		t.Fatal("alternate road should protect forward unit")
	}
	state.Nodes[2].Owner = 1
	if !s.refreshSupply(state, 1, 2, 120) || state.Seats[1].Teams[0].CutUntil != 1020 || state.Seats[0].Score != 20 {
		t.Fatal("cut did not create exact 15-minute weakening and score")
	}
	if s.refreshSupply(state, 1, 2, 121) || state.Seats[1].Teams[0].CutUntil != 1020 {
		t.Fatal("repeated disconnected check refreshed effects")
	}
	state.Nodes[1].Owner = 2
	if s.refreshSupply(state, 1, 2, 122) || state.Seats[1].Teams[0].CutUntil != 0 || !state.Seats[1].Teams[0].Connected {
		t.Fatal("reconnection did not immediately remove weakening")
	}
}

func TestDeadArmyRestoresOnlyAtConnectedBaseAndExileOnce(t *testing.T) {
	r := testRules(t)
	s := Service{rules: r}
	state := &ShardState{Server: 1001, Start: 100, End: 220000, Week: 20261130, Number: 1}
	p := &state.Seats[0]
	p.Base, p.Grain, p.Score = 1, 300, 123
	state.Nodes[0].Owner = 1
	a := &p.Teams[0]
	*a = Army{Position: 1, Connected: true, Units: []Fighter{testFighter(100, 0)}}
	a.Units[0].HP = 0
	s.defeatedArmy(p, a, 100)
	if err := s.resupply(state, 1, a, 279); err != ErrLocked {
		t.Fatalf("early resupply: %v", err)
	}
	if err := s.resupply(state, 1, a, 280); err != nil || a.Units[0].HP != 25 || p.Grain != 270 {
		t.Fatalf("restore state %+v, %v", a, err)
	}
	s.loseBase(state, 1, 300)
	if p.Eliminated || p.Base == 0 || p.Base == 1 || p.Exiles != 1 || p.ShieldUntil != 2100 || p.Score != 123 || a.Units[0].HP != 100 {
		t.Fatalf("wrong exile state %+v", p)
	}
	s.loseBase(state, 1, 301)
	if !p.Eliminated || p.Base != 0 || p.Score != 123 {
		t.Fatalf("second defeat failed to eliminate %+v", p)
	}
}

func TestFloodClearsFireAndSharedCampGuard(t *testing.T) {
	r := testRules(t)
	s := Service{rules: r}
	state := &ShardState{Start: 1, End: 216000}
	const dam = 103
	first := r.Flood[dam-1][0]
	state.Nodes[first-1] = NodeState{Owner: 2, Camp: true, BurnUntil: 2000}
	state.Seats[1].Teams[0] = Army{Position: first, Units: []Fighter{testFighter(100, 104), testFighter(100, 104)}}
	rule := r.tactics["flood"]
	s.flood(state, 1, dam, 1801, rule)
	tile := state.Nodes[first-1]
	if !tile.Camp || !tile.CampGuardSpent || tile.BurnUntil != 0 || tile.FloodUntil != 2701 {
		t.Fatalf("wrong first camp flood %+v", tile)
	}
	s.flood(state, 1, dam, 3601, rule)
	tile = state.Nodes[first-1]
	if tile.Camp || tile.FloodUntil != 4501 {
		t.Fatalf("duplicate guard carrier created a second charge %+v", tile)
	}
}

func TestMapFireTicksAtInclusiveEndOfLastMinute(t *testing.T) {
	rules := testRules(t)
	s := Service{rules: rules}
	const end = 960
	state := &ShardState{Start: 60, End: 2000}
	state.Nodes[0] = NodeState{BurnSince: 60, BurnUntil: end}
	army := &state.Seats[0].Teams[0]
	*army = Army{Position: 1, EnteredAt: end - 60, Units: []Fighter{testFighter(10000, 0)}}

	s.hazard(state, end)
	after := army.Units[0].HP
	if want := int64(10000) - portion(10000, rules.tactics["fire"].MapLoss); after != want {
		t.Fatalf("HP at expiration = %d, want %d", after, want)
	}
	s.hazard(state, end+60)
	if army.Units[0].HP != after {
		t.Fatal("expired fire dealt another tick of map damage")
	}
}

func TestStandingExcludesBotsButKeepsEliminatedHumans(t *testing.T) {
	s := &ShardState{}
	s.Seats[0] = Seat{Role: model.Role{RoleID: 1}, Score: 30, ThroneSeconds: 5, Reached: 100, Eliminated: true}
	s.Seats[1] = Seat{Role: model.Role{RoleID: 2}, Score: 30, ThroneSeconds: 7, Reached: 101}
	s.Seats[2] = Seat{Role: model.Role{RoleID: 3}, Score: 500, AI: 1}
	s.Seats[3] = Seat{Role: model.Role{RoleID: 4}, Score: 0}
	got := standings(s, 1)
	if len(got) != 2 || got[0].RoleID != 2 || got[1].RoleID != 1 {
		t.Fatalf("invalid score ranks %+v", got)
	}
}
