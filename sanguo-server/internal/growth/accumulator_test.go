package growth

import (
	"reflect"
	"strconv"
	"testing"

	"sanguo-server/internal/battle"
)

func TestPanelAccumulatorOrdering(t *testing.T) {
	var raw battle.StatBlock
	raw[battle.StatHP], raw[battle.StatCritRate] = 100, .10
	var p PanelAccumulator
	p.AddFlat(battle.StatHP, 20)
	p.AddLocalPct(battle.StatHP, .10)
	p.AddGlobalFlat(battle.StatHP, 10)
	p.AddGlobalPct(battle.StatHP, .50)
	p.AddSpecial(battle.StatHP, 7, 1000)
	p.AddLocalPct(battle.StatCritRate, .05)
	p.AddGlobalFlat(battle.StatCritRate, .10)
	p.AddSpecial(battle.StatCritRate, .02, 0)
	stats := p.Bake(raw)
	closeTo(t, stats[battle.StatHP], 241)
	closeTo(t, stats[battle.StatCritRate], .27)
	if n := testing.AllocsPerRun(100, func() { panelBenchmarkResult = p.Bake(raw) }); n != 0 {
		t.Fatalf("panel bake allocates %f times per call", n)
	}
}

func TestRegisteredContributorUsesIndependentZones(t *testing.T) {
	start := testBaker(t)
	added, err := Load("../../configs", func(input Contribution) (PanelAccumulator, error) {
		var b PanelAccumulator
		if input.Hero.Slot == 0 {
			b.AddSpecial(battle.StatATK, 1050, 0)
		}
		return b, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := sample(3401)
	f.Heroes[0].Slot = 0
	a := Account{Level: 10}
	without := panelOf(t, start, a, f)
	with := panelOf(t, added, a, f)
	closeTo(t, with.Stats[battle.StatATK]-without.Stats[battle.StatATK], 1050)
}

func TestBasicBattlePreparationReusesOutputWithoutAllocations(t *testing.T) {
	baker := testBaker(t)
	formation := sample(3401)
	account := Account{Level: 10}
	var units [6]battle.SquadUnit
	var count int
	var err error
	allocations := testing.AllocsPerRun(100, func() {
		count, err = baker.BakeInto(account, formation, &units)
	})
	if err != nil || count != 1 || allocations != 0 {
		t.Fatalf("units=%d allocs=%f err=%v", count, allocations, err)
	}
}

func TestRichBattlePreparationKeepsOwnedModifiersAndZeroTemporaryAllocations(t *testing.T) {
	baker := testBaker(t)
	account := Account{Level: 120, MountRank: 40, TreasureRank: 40}
	var formation Formation
	for i, id := range []int{1201, 1102, 3401, 6401, 6101, 3201} {
		formation.Heroes = append(formation.Heroes, Hero{
			UnitID: "panel/" + strconv.Itoa(id), GeneralID: id, Slot: i, Level: 120, Stars: 3,
			Potential: 12, Awakening: 5, Divine: 6, PassiveLevel: 12, UltimateLevel: 12,
			Equipment: map[string]Piece{"armor": {Quality: "purple", Enhance: 100, Refine: 40}, "weapon": {Quality: "purple", Enhance: 100, Refine: 40}},
		})
	}
	var dst [6]battle.SquadUnit
	var count int
	var err error
	allocations := testing.AllocsPerRun(100, func() {
		count, err = baker.BakeInto(account, formation, &dst)
	})
	if err != nil || count != 6 || allocations != 0 {
		t.Fatalf("rich numeric panel: units=%d allocs=%f err=%v", count, allocations, err)
	}

	account.NobilityRank = 70
	count, err = baker.BakeInto(account, formation, &dst)
	if err != nil || count != 6 {
		t.Fatalf("rich conditional panel: units=%d err=%v", count, err)
	}
	detailed, err := baker.BakeDetailed(account, formation)
	if err != nil || !reflect.DeepEqual(dst[:], detailed.Units) {
		t.Fatalf("rich bake entrypoints disagree: %v", err)
	}
	first := dst[0]
	const modifier = "nobility_pvp_band"
	band := first.Modifiers[modifier]
	if band <= 0 {
		t.Fatal("the fixture must emit a conditional modifier")
	}
	if _, err := baker.BakeInto(account, formation, &dst); err != nil {
		t.Fatal(err)
	}
	first.Modifiers[modifier] = -1
	detailed.Conditional[first.UnitID][modifier] = -2
	if dst[0].Modifiers[modifier] != band || dst[1].Modifiers[modifier] != band || detailed.Units[0].Modifiers[modifier] != band {
		t.Fatal("rebaking or exporting snapshots aliased modifier maps between independently owned results")
	}
}

func TestPanelModifiersRetainOrderingAndValuesWhenInlineStorageOverflows(t *testing.T) {
	var mods panelModifiers
	for i := 9; i >= 0; i-- {
		mods.add(strconv.Itoa(i), float64(i+1))
	}
	mods.add("5", .5)
	mods.remove("0")
	var scratch [8]string
	keys := mods.keys(scratch[:0])
	want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
	if !reflect.DeepEqual(keys, want) || mods.get("5") != 6.5 || len(mods.toMap()) != 9 {
		t.Fatalf("overflowed modifiers: keys=%v values=%v", keys, mods.toMap())
	}
	for _, key := range keys {
		mods.remove(key)
	}
	if !mods.empty() || mods.toMap() != nil {
		t.Fatal("empty modifier set retained a snapshot output")
	}
}

var panelBenchmarkResult battle.StatBlock
var preparationBenchmarkResult Result

func BenchmarkPanelAccumulatorBake(b *testing.B) {
	var raw battle.StatBlock
	raw[battle.StatHP], raw[battle.StatATK], raw[battle.StatSPD] = 55000, 1800, 120
	var p PanelAccumulator
	p.AddFlat(battle.StatHP, 10000)
	p.AddLocalPct(battle.StatHP, .45)
	p.AddGlobalPct(battle.StatATK, .25)
	p.AddSpecial(battle.StatSPD, 15, 500)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		panelBenchmarkResult = p.Bake(raw)
	}
}

func BenchmarkBuildFormationPanel(b *testing.B) {
	baker, err := Load("../../configs")
	if err != nil {
		b.Fatal(err)
	}
	f := sample(3401)
	a := Account{Level: 10}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		preparationBenchmarkResult, err = baker.BakeDetailed(a, f)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBakeTeamInto(b *testing.B) {
	baker, err := Load("../../configs")
	if err != nil {
		b.Fatal(err)
	}
	f := sample(3401)
	a := Account{Level: 10}
	var units [6]battle.SquadUnit
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if n, err := baker.BakeInto(a, f, &units); err != nil || n != 1 {
			b.Fatalf("baked %d units: %v", n, err)
		}
	}
	panelBenchmarkResult = units[0].Stats
}
