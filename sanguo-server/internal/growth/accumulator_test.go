package growth

import (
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
