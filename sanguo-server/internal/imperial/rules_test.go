package imperial

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func productionRules(t *testing.T) *Rules {
	t.Helper()
	r, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestImperialWindowsAndLegionCaps(t *testing.T) {
	r := productionRules(t)
	if r.legion.Capacity != 8 || r.legion.MergedCapacity != 10 || r.legion.CreateGold != 500 ||
		r.legion.DiscountGold != 200 || r.legion.Cooldown != 4 || r.legion.Inactive != 72 ||
		r.legion.Boss.HP != 12 || r.legion.Research.PerDay != 30 {
		t.Fatal("unexpected legion configuration")
	}
	thursday := time.Date(2026, 12, 3, 22, 0, 0, 0, clock.Location())
	if !r.during(thursday, "registration") || r.during(thursday.Add(-time.Second), "registration") {
		t.Fatal("registration bounds")
	}
	close := thursday.Add(21*time.Hour + 55*time.Minute)
	if r.during(close, "registration") || !r.during(close.Add(-time.Second), "registration") {
		t.Fatal("registration stop")
	}
	auction := time.Date(2026, 12, 6, 21, 5, 0, 0, clock.Location())
	if !r.during(auction, "auction") || r.during(auction.Add(-time.Second), "auction") || r.during(auction.Add(30*time.Minute), "auction") {
		t.Fatal("auction half-open boundaries")
	}
}

func TestImperialBracketsPlaceEachLegionOnce(t *testing.T) {
	r := productionRules(t)
	s := &Service{rules: r}
	now := time.Date(2026, 12, 6, 16, 0, 0, 0, clock.Location())
	for _, want := range []struct {
		count  int
		groups string
	}{{1, "[1]"}, {8, "[8]"}, {9, "[8 1]"}, {12, "[8 4]"}, {17, "[8 5 4]"}, {25, "[8 8 5 4]"}} {
		w := warWeek{Entries: make(map[int64]registration)}
		for index := 1; index <= want.count; index++ {
			id := int64(index)
			w.Entries[id] = registration{Legion: id, Signed: id}
		}
		s.maybeBracket(&w, now)
		if len(w.Ranked) != want.count {
			t.Fatalf("%d entries produced %d ranked", want.count, len(w.Ranked))
		}
		if want.count <= 8 && len(w.Saturday) != 1 || want.count > 8 && len(w.Saturday) != 8 {
			t.Fatalf("%d entrants wrong semifinal count %d", want.count, len(w.Saturday))
		}
		var ids []int64
		var counts []int
		nextRank := 1
		for _, room := range w.Final {
			ids = append(ids, room.Members...)
			counts = append(counts, len(room.Members))
			if room.StartRank != nextRank {
				t.Fatalf("%d duplicate division rank", want.count)
			}
			nextRank += len(room.Members)
		}
		slices.Sort(ids)
		for i, id := range ids {
			if id != int64(i+1) {
				t.Fatalf("%d malformed entrants: %v", want.count, ids)
			}
		}
		if fmt.Sprint(counts) != want.groups {
			t.Fatalf("%d placements %v want %s", want.count, counts, want.groups)
		}
	}
}

func TestImperialGateAndHallAuthority(t *testing.T) {
	r := productionRules(t)
	s := &Service{rules: r}
	room := r.newRoom([]int64{1, 2}, 0, 1, "final", 1000, 4600)
	if len(room.Gates) != 4 || room.Tokens[1] != 13 || room.Tokens[2] != 13 || len(r.war.Final.Equipment) != 4 {
		t.Fatalf("wrong authored fortification or seed bonus: %+v", room)
	}
	room.Camp[1] = "camp1"
	room.Nodes["supply1"] = holding{Legion: 1, Since: 1001}
	team := warTeam{Role: model.Role{RoleID: 10}, Legion: 1, At: "supply1", Equipment: "ram", EquipRank: 1, Durability: 100, GateTarget: "gate1"}
	s.damageGate(&room, team, 1100)
	if room.Gates["gate1"] != 9010 || room.Scores[1].GateDamage != 990 || room.Contributions[10].Points != 18 {
		t.Fatalf("expected measured ram damage and contribution: %+v %+v", room.Gates, room.Contributions)
	}
	s.scoreRoom(&room, 2200)
	if room.Gates["gate1"] != 0 || room.Gates["gate2"] != 10000 {
		t.Fatalf("breach fallback %+v", room.Gates)
	}
	room.Nodes["hall"] = holding{Legion: 1, Since: 2210, Counted: 2210}
	s.scoreRoom(&room, 2219)
	if room.Scores[1].Points != 0 {
		t.Fatal("hall before occupation grace")
	}
	s.scoreRoom(&room, 4020)
	if room.Winner != 1 || !room.Frozen || room.Scores[1].Points != 18000 {
		t.Fatalf("hall early victory %+v", room.Scores[1])
	}
}

func TestSiegeTowerBypassesIntactGateDefendersWithoutChangingTheSnapshot(t *testing.T) {
	r := productionRules(t)
	room := r.newRoom([]int64{1, 2}, 0, 1, "final", 1000, 4600)
	room.Nodes["supply1"] = holding{Legion: 2}
	room.Nodes["forest1"] = holding{Legion: 2}
	room.Nodes["hall"] = holding{Legion: 2}
	machine, ok := r.machine("siege_tower")
	if !ok || len(machine.Tower) != 5 {
		t.Fatalf("missing modeled Siege Tower ranks: %+v", machine)
	}
	const defenderDEF = 1250.0
	a := warTeam{Role: model.Role{RoleID: 10}, Legion: 1, Equipment: machine.ID, Durability: 100, Units: []battle.SquadUnit{
		{UnitID: "a", Stats: battle.StatBlock{battle.StatDEF: 46}},
	}}
	d := warTeam{Role: model.Role{RoleID: 20}, Legion: 2, Units: []battle.SquadUnit{
		{UnitID: "d", Stats: battle.StatBlock{battle.StatDEF: defenderDEF, battle.StatHP: 10000}},
	}}
	for i, bp := range machine.Tower {
		a.EquipRank = i + 1
		if bp != 10000 {
			t.Fatalf("configured Siege Tower rank %d ignores %d bp", i+1, bp)
		}
		attack, defense := r.roomForces(a, d, r.gateDefense(room, "supply1", 2))
		want := defenderDEF * (1 - float64(bp)/10000)
		if defense[0].Stats[battle.StatDEF] != want || defense[0].Stats[battle.StatHP] != 10000 ||
			attack[0].Stats[battle.StatDEF] != 46 || d.Units[0].Stats[battle.StatDEF] != defenderDEF {
			t.Fatalf("rank %d combat did not isolate defender wall defense: %+v %+v", i+1, attack, defense)
		}
	}
	before := room.Gates["gate1"]
	for _, tt := range []struct {
		name, phase, node string
		hp, defender      int64
		durability        int
	}{
		{"ordinary field", "final", "forest1", before, 2, 100},
		{"the hall", "final", "hall", before, 2, 100},
		{"breached gate", "final", "supply1", 0, 2, 100},
		{"the node is held by another legion", "final", "supply1", before, 1, 100},
		{"qualification", "friday", "supply1", before, 2, 100},
		{"worn equipment", "final", "supply1", before, 2, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			room.Phase, room.Gates["gate1"], a.Durability = tt.phase, tt.hp, tt.durability
			_, defense := r.roomForces(a, d, r.gateDefense(room, tt.node, tt.defender))
			if defense[0].Stats[battle.StatDEF] != defenderDEF {
				t.Fatalf("unqualified bonus mutated defense: %+v", defense)
			}
		})
	}
}

func TestImperialPayoutRemaindersAndPredictionBounds(t *testing.T) {
	r := productionRules(t)
	s := &Service{rules: r}
	var eligible []contribution
	for i := 1; i <= 5; i++ {
		eligible = append(eligible, contribution{Role: model.Role{RoleID: int64(i)}, Points: int64(6 - i)})
	}
	parts := splitAuction(1000, eligible, r.war.Auction)
	want := []int64{195, 195, 170, 170, 170}
	var got []int64
	for _, p := range parts {
		got = append(got, p.Amount)
	}
	if !slices.Equal(want, got) {
		t.Fatalf("auction payout %v want %v", got, want)
	}
	if nextBid(101, 80, r.war.Auction.Raise) != 112 || nextBid(0, 80, r.war.Auction.Raise) != 80 {
		t.Fatal("auction minimum increment rounds down")
	}
	lot := r.lot["tally"]
	if validBid(lot.Buyout, lot.Buyout-1, lot, r.war.Auction.Raise, false) ||
		!validBid(lot.Buyout, lot.Buyout-1, lot, r.war.Auction.Raise, true) {
		t.Fatal("an immediate buyout should remain available below its price, even if further rounds cannot meet the ordinary increment")
	}
	w := warWeek{Final: []warRoom{{Members: []int64{1, 2}}}, Votes: map[int64]ballot{10: {ByLegion: map[int64]int64{1: 1000}}}}
	odds := s.predictOdds(w)
	if odds[1] != 15000 || odds[2] != 30000 {
		t.Fatalf("parimutuel odds %v", odds)
	}
}
