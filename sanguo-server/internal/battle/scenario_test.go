package battle

import (
	"math/rand"
	"slices"
	"testing"
)

func stageBenchmarkTeam() ([1]SquadUnit, [1]SquadUnit) {
	a := SquadUnit{UnitID: "test:front", GeneralID: 1101, Name: "前阵", Level: 20, Row: 1, Col: 3, Troop: TroopSpear,
		Stats: StatBlock{StatHP: 2e9, StatATK: 45000, StatDEF: 6000, StatSPD: 200, StatCritDmg: 1.5}}
	d := a
	d.UnitID, d.GeneralID, d.Name = "test:enemy", 1201, "守阵"
	return [1]SquadUnit{a}, [1]SquadUnit{d}
}

func TestScenarioDamageTrialNeverLosesBossHealth(t *testing.T) {
	att, def := stageBenchmarkTeam()
	def[0].Stats[StatHP] = 10
	att[0].Stats[StatATK] = 3e8
	result := SimulateWithScenario(BattleRequest{Seed: 42, SceneType: "demon_boss", Attackers: att[:], Defenders: def[:]}, nil,
		Scenario{DurationSeconds: 60, InfiniteDefender: true})
	if result.TotalTicks != 600 || result.ResultReason != "damage_trial_end" || result.FinalUnits[1].HP != 10 {
		t.Fatalf("damage trial ended early or lost boss health: ticks=%d reason=%s units=%v", result.TotalTicks, result.ResultReason, result.FinalUnits)
	}
	var peak int64
	for _, ev := range result.Events {
		if ev.TargetID == def[0].UnitID {
			peak = max(peak, ev.Damage)
		}
	}
	if peak <= 10 {
		t.Fatal("trial replay did not record a single hit above displayed boss HP")
	}
}

func TestScenarioFireUsesTenConfiguredPulsesAndCarryKeepsDeath(t *testing.T) {
	att, def := stageBenchmarkTeam()
	base := BattleRequest{Seed: 23, SceneType: "pve_main", Attackers: att[:], Defenders: def[:]}
	result := SimulateWithScenario(base, nil, Scenario{Mechanic: "fire", Ignite: true, DurationSeconds: 12})
	var pulses int
	for _, ev := range result.Events {
		if ev.SkillLabel == "上风口火攻" {
			pulses++
			if ev.Damage != 40_000_000 {
				t.Fatal(ev)
			}
		}
	}
	if pulses != 10 {
		t.Fatalf("got %d fire pulses", pulses)
	}
	att[0].Carry = &CarryState{HP: 0, Rage: 200}
	base.SceneType = "bagua_maze"
	result = SimulateWithScenario(base, nil, Scenario{CarryHP: true})
	if result.WinnerSide != 1 || result.FinalUnits[0].HP != 0 {
		t.Fatal("fallen maze general deployed alive")
	}
}

func TestSupplyCutCanAffectBothSandtableArmies(t *testing.T) {
	rules, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	attack, defend := stageBenchmarkTeam()
	defend[0].Side = 1
	loop := &battleLoop{rules: rules, scenario: Scenario{SupplyCutBoth: true}}
	loop.units = []*runtimeUnit{{cfg: attack[0], hp: 100}, {cfg: defend[0], hp: 100}}
	loop.fx = newEffectRuntime(loop)
	loop.fx.applyTerrain()
	for _, unit := range loop.units {
		if loop.fx.stats(unit)[StatDEF] >= unit.cfg.Stats[StatDEF] {
			t.Fatalf("side %d retained base defense after a supply cut", unit.cfg.Side)
		}
	}
}

func TestFreshSandtableAmbushAddsRageDuringCarry(t *testing.T) {
	rules, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	attack, _ := stageBenchmarkTeam()
	attack[0].Carry = &CarryState{HP: 100, Rage: 100}
	side := 0
	for _, fresh := range []bool{false, true} {
		loop := &battleLoop{rules: rules, scenario: Scenario{FreshAmbush: fresh}, req: BattleRequest{SceneType: "sandtable", AmbushSide: &side}}
		u := &runtimeUnit{cfg: attack[0], hp: 100, rage: 100}
		loop.units = []*runtimeUnit{u}
		loop.fx = newEffectRuntime(loop)
		loop.fx.applyTerrain()
		want := 100.0
		if fresh {
			want += float64(rules.terrain["ambush"].AmbushRage)
		}
		if u.rage != want {
			t.Fatalf("fresh=%v rage=%v want=%v", fresh, u.rage, want)
		}
	}
}

var scenarioDamageBenchmark DamageResult

func BenchmarkResolveDamage(b *testing.B) {
	a, d := stageBenchmarkTeam()
	input := DamageInput{Attacker: a[0].Stats, Defender: d[0].Stats, AttackerTroop: TroopSpear, DefenderTroop: TroopCav, SkillRatio: 2.4, RollCrit: .1, RollBlock: .9}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		scenarioDamageBenchmark = ResolveDamage(input)
	}
}

func BenchmarkBattleTick(b *testing.B) {
	a, d := stageBenchmarkTeam()
	l := &battleLoop{rules: &RuleSet{Loop: DefaultLoopRules()}, rng: rand.New(rand.NewSource(42)), events: make([]ReplayEvent, 0, 64), turns: make([]battleTurn, 0, 2)}
	d[0].Side = 1
	l.units = []*runtimeUnit{{cfg: a[0], hp: int64(a[0].Stats[StatHP]), x: 450, y: 450}, {cfg: d[0], hp: int64(d[0].Stats[StatHP]), x: 460, y: 450}}
	l.fx = newEffectRuntime(l)
	l.fx.open()
	l.tick = 1
	l.actions()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.events = l.events[:0]
		for _, u := range l.units {
			u.hp = int64(u.cfg.Stats[StatHP])
			u.rage = 0
			u.cooldownUntil = 0
			u.damageRageReady = 0
		}
		l.fx.step()
		l.actions()
	}
}

func BenchmarkConfiguredSkillTick(b *testing.B) {
	rules := loadTestAbilities(b)
	for _, row := range []struct {
		name        string
		generalID   int
		extraTarget bool
	}{
		{"Direct", 1101, false},
		{"MultipleTargets", 1201, true},
		{"Status", 1102, false},
	} {
		b.Run(row.name, func(b *testing.B) {
			a, d := stageBenchmarkTeam()
			a[0].GeneralID, a[0].UltLevel, d[0].Side = row.generalID, 1, 1
			units := []SquadUnit{a[0], d[0]}
			if row.extraTarget {
				other := d[0]
				other.UnitID, other.Row = "test:other", 2
				units = append(units, other)
			}
			l := profileLoop(rules, BattleRequest{}, units...)
			l.turns = make([]battleTurn, 0, len(l.units))
			l.events = make([]ReplayEvent, 0, 64)
			l.units[0].x, l.units[1].x = 450, 460
			l.tick = 1
			l.fx.open()
			tick := func() {
				l.events = l.events[:0]
				for _, unit := range l.units {
					unit.hp = int64(unit.cfg.Stats[StatHP])
					unit.rage, unit.cooldownUntil, unit.damageRageReady = 0, 0, 0
				}
				l.units[0].rage = rules.Loop.Rage.Max
				l.fx.step()
				l.actions()
			}
			tick()
			if !slices.ContainsFunc(l.events, func(e ReplayEvent) bool { return e.Type == "cast" }) {
				b.Fatal("configured skill was not cast")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tick()
			}
		})
	}
}
