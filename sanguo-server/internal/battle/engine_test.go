package battle

import (
	"math"
	"math/rand"
	"path/filepath"
	"reflect"
	"testing"
)

func sampleSquad(id string, troop TroopType, hp, atk, spd float64) SquadUnit {
	u := SquadUnit{UnitID: id, Troop: troop}
	u.Stats[StatHP], u.Stats[StatATK], u.Stats[StatSPD] = hp, atk, spd
	return u
}

func sampleLoop(cfgs ...SquadUnit) *battleLoop {
	l := &battleLoop{rules: &RuleSet{Loop: DefaultLoopRules()}, rng: rand.New(rand.NewSource(2)), tick: 1}
	for _, cfg := range cfgs {
		x, y := l.rules.Loop.origin(cfg.Side, cfg.Row, cfg.Col)
		l.units = append(l.units, &runtimeUnit{cfg: cfg, hp: int64(cfg.Stats[StatHP]), x: x, y: y})
	}
	l.fx = newEffectRuntime(l)
	return l
}

func TestSandtableTimeoutPreservesZeroAndNonzeroCarry(t *testing.T) {
	r := DefaultLoopRules()
	r.Field.TimeoutTicks = 1
	a := sampleSquad("archer", TroopSpear, 900, 100, 120)
	a.Stats[StatRageInit] = 1000
	a.Carry = &CarryState{HP: 215, Rage: 630}
	b := sampleSquad("enemy", TroopSpear, 500, 10, 120)
	b.Carry = &CarryState{HP: 233, Rage: 0}
	dead := sampleSquad("fallen", TroopSpear, 1000, 10, 120)
	dead.Carry = &CarryState{HP: 0, Rage: 20}
	req := BattleRequest{Seed: 2, SceneType: "sandtable", Attackers: []SquadUnit{a, dead}, Defenders: []SquadUnit{b}}
	replay := SimulateWithRules(req, &RuleSet{Loop: r})
	if replay.WinnerSide != -1 || replay.ResultReason != "draw_keep_hp" || replay.TotalTicks != 1 {
		t.Fatalf("wrong wheel verdict: %+v", replay)
	}
	expected := map[string]CarryState{"archer": *a.Carry, "enemy": *b.Carry, "fallen": *dead.Carry}
	for _, u := range replay.FinalUnits {
		if u.CarryState != expected[u.UnitID] {
			t.Errorf("wrong carry for %s: %+v", u.UnitID, u)
		}
	}
	for _, e := range replay.Events {
		if e.ActorID == "fallen" {
			t.Errorf("dead unit acted: %+v", e)
		}
	}
	req.SceneType = "pve_main"
	a.Stats[StatRageInit] = 0
	req.Attackers = []SquadUnit{a}
	replay = SimulateWithRules(req, &RuleSet{Loop: r})
	if replay.WinnerSide != 1 || replay.FinalUnits[0].HP != 900 {
		t.Fatalf("PVE must start full and favor defense on timeout: %+v", replay)
	}
}

func TestEliminationOnDeadlineUsesCorrectWinner(t *testing.T) {
	r := DefaultLoopRules()
	r.Field.TimeoutTicks = 1
	r.Grid.AttackerX = []float64{300, 300, 300, 300}
	r.Grid.DefenderX = []float64{350, 350, 350, 350}
	a := sampleSquad("a", TroopShield, 100, 200, 200)
	b := sampleSquad("d", TroopShield, 30, 100, 120)
	req := BattleRequest{Seed: 4, SceneType: "sheji_city", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}
	result := SimulateWithRules(req, &RuleSet{Loop: r})
	if result.WinnerSide != 0 || result.TotalTicks != 1 || result.ResultReason != "elimination" || result.FinalUnits[1].HP != 0 {
		t.Fatalf("last-tick attack failed to finish: %+v", result)
	}
	death := 0
	for _, event := range result.Events {
		if event.Type == "death" {
			death++
		}
		if event.Type == "hit" && event.Damage != 30 {
			t.Errorf("overkill reported as actual loss: %+v", event)
		}
	}
	if death != 1 {
		t.Fatalf("unexpected death count %d", death)
	}
}

func TestBasicRageLimitDodgeCritCooldownAndLifesteal(t *testing.T) {
	a := sampleSquad("a", TroopShield, 1000, 100, 120)
	b := sampleSquad("b", TroopShield, 1000, 10, 120)
	b.Side = 1
	l := sampleLoop(a, b)
	u, v := l.units[0], l.units[1]
	v.cfg.Stats[StatDodgeRate] = .6
	if loss := l.strike(u, v, 1, false, "", true); loss != 0 || u.rage != 0 || v.rage != 0 {
		t.Fatalf("dodged hit changed hp/rage: %d %v %v", loss, u.rage, v.rage)
	}
	v.cfg.Stats[StatDodgeRate] = 0
	u.cfg.Stats[StatCritRate] = 1
	l.strike(u, v, 1, false, "", true)
	l.strike(u, v, 1, false, "", true)
	if u.rage != 440 || v.rage != 110 {
		t.Fatalf("unexpected crit/received rage: %v %v", u.rage, v.rage)
	}
	l.tick += 5
	l.strike(u, v, 1, false, "", true)
	if u.rage != 660 || v.rage != 220 {
		t.Fatalf("damage cd failed: %v %v", u.rage, v.rage)
	}
	u.cfg.Stats[StatLifeSteal] = .6
	u.hp = 100
	v.hp = 10
	l.strike(u, v, 1, false, "", true)
	if u.hp != 106 || u.rage != 1000 {
		t.Fatalf("actual-loss healing/capped kill rage failed: hp=%d rage=%v", u.hp, u.rage)
	}
}

func TestFlankAndInterceptionUseBoardAndSurvival(t *testing.T) {
	a := sampleSquad("mounted", TroopCav, 100, 10, 120)
	row1 := sampleSquad("shield", TroopShield, 100, 10, 120)
	row1.Side = 1
	bow := sampleSquad("bow", TroopArcher, 100, 10, 120)
	bow.Side = 1
	bow.Row = 2
	guard := sampleSquad("guard", TroopSpear, 100, 10, 120)
	guard.Side = 1
	unit := sampleSquad("allybow", TroopArcher, 100, 10, 120)
	l := sampleLoop(a, row1, bow, guard, unit)
	if got := l.basicTarget(l.units[0]); got != l.units[3] {
		t.Fatalf("cavalry ignored spear: %+v", got.cfg)
	}
	if got := l.basicTarget(l.units[3]); got != l.units[0] {
		t.Fatal("spear did not protect the ranged unit")
	}
	l.units[3].hp = 0
	if got := l.basicTarget(l.units[0]); got != l.units[2] {
		t.Fatal("cavalry did not flank after guard fell")
	}
}

func TestLoadedFormulaBoardAndDeterministicEvents(t *testing.T) {
	r, err := LoadLoopRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	a := sampleSquad("a", TroopSpear, 3000, 100, 120)
	a.Row = 1
	a.Col = 3
	b := sampleSquad("b", TroopCav, 2300, 120, 120)
	b.Row = 2
	b.Col = 3
	a.Stats[StatCritRate] = .35
	b.Stats[StatBlockRate] = .40
	req := BattleRequest{Seed: 2026, SceneType: "pve", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}
	first := SimulateWithRules(req, &RuleSet{Loop: r})
	second := SimulateWithRules(req, &RuleSet{Loop: r})
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same seed, config and formations produced different events")
	}
	moved := false
	for _, e := range first.Events {
		if e.Type == "move" {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatal("out-of-range melee squads did not march")
	}
	// 修改本场规则快照后，独立的普攻系数确实读取这份快照。
	in := DamageInput{Attacker: a.Stats, Defender: b.Stats, AttackerTroop: TroopSpear, DefenderTroop: TroopCav, RollCrit: 1, RollBlock: 1, RollDodge: 1}
	before := resolveDamage(in, &r.Resolve).Damage
	r.Resolve.Counter.Advantage = 2.5
	if after := resolveDamage(in, &r.Resolve).Damage; after != 2*before {
		t.Fatalf("runtime counter parameters ignored: %d -> %d", before, after)
	}
}

func TestConditionalGrowthBonusesDoNotRepeat(t *testing.T) {
	a := sampleSquad("a", TroopCav, 1000, 100, 120)
	b := sampleSquad("b", TroopCav, 1000, 100, 120)
	b.Side = 1
	a.Modifiers = map[string]float64{"first_charge": .4, "first_hit": .45, "reflect_damage": 1}
	b.Modifiers = map[string]float64{"reflect_damage": .1}
	l := sampleLoop(a, b)
	u, v := l.units[0], l.units[1]
	first := l.strike(u, v, 1, false, "", true)
	second := l.strike(u, v, 1, false, "", true)
	if first != 185 || second != 100 || v.hp != 715 || u.hp != 971 {
		t.Fatalf("opening bonus or reflection repeated: first=%d second=%d hp=%d/%d", first, second, u.hp, v.hp)
	}
	u.cfg.Modifiers = map[string]float64{"double_shot_chance": 1}
	v.cfg.Modifiers = nil
	rageBefore := u.rage
	l.strike(u, v, 1, false, "", true)
	if v.hp != 515 || u.rage-rageBefore != 180 {
		t.Fatalf("two arrows must only award one basic attack's rage: hp=%d rage=%v", v.hp, u.rage)
	}
}

func TestGrowthLethalShieldAndNobility(t *testing.T) {
	a := sampleSquad("a", TroopShield, 1000, 100, 120)
	b := sampleSquad("b", TroopShield, 1000, 100, 120)
	b.Side = 1
	a.Modifiers = map[string]float64{"nobility_pvp_band": 18}
	b.Modifiers = map[string]float64{"once_lethal_shield_hp": .2}
	l := sampleLoop(a, b)
	u, v := l.units[0], l.units[1]
	v.hp = 50
	if loss := l.applyDamage(u, v, 100, "试算"); loss != 0 || v.hp != 50 {
		t.Fatalf("first lethal hit should consume growth shield: %d", loss)
	}
	if loss := l.applyDamage(u, v, 150, "试算"); loss != 50 || v.hp != 0 {
		t.Fatalf("unspent shield must carry, once-only charge exhausted: %d", loss)
	}
	v.hp = 1000
	v.cfg.Modifiers = nil
	l.req.SceneType = "pve"
	if pve := l.strike(u, v, 1, false, "", true); pve != 100 {
		t.Fatalf("PvE used PvP honor: %d", pve)
	}
	l.req.SceneType = "arena"
	if pvp := l.strike(u, v, 1, false, "", true); pvp != 112 {
		t.Fatalf("18 vs 0 should hit 12%% cap: %d", pvp)
	}
}

func TestHighDamageSaturatesAndOnlyActualLossIsApplied(t *testing.T) {
	a := sampleSquad("a", TroopCav, 4e18, 6e18, 150)
	b := sampleSquad("b", TroopArcher, 3000, 10, 120)
	b.Side = 1
	a.Stats[StatLifeSteal] = .6
	a.Stats[StatHealBonus] = 2
	a.Stats[StatFinalDmgUp] = 3
	a.Stats[StatCritDmg] = 4
	a.Stats[StatCritRate] = 1
	in := DamageInput{Attacker: a.Stats, Defender: b.Stats, AttackerTroop: a.Troop, DefenderTroop: b.Troop, SkillRatio: 8, IsSkill: true}
	raw := ResolveDamage(in)
	if raw.Damage != math.MaxInt64 || raw.LifeHeal != math.MaxInt64 || CalcUnitPower(a.Stats, 15, 15) != math.MaxInt64 {
		t.Fatalf("damage/heal/power overflowed: %+v", raw)
	}
	l := sampleLoop(a, b)
	u, v := l.units[0], l.units[1]
	u.hp = 1
	if actual := l.directEffectStrike(u, v, 8, true, "高值"); actual != 3000 || u.hp != 5401 || v.hp != 0 {
		t.Fatalf("actual damage or heal overflow: %d %d %d", actual, u.hp, v.hp)
	}
	if roundAmount(math.NaN()) != 0 || roundAmount(-1) != 0 || roundAmount(math.Inf(1)) != math.MaxInt64 {
		t.Fatal("invalid amount normalization")
	}
}

func TestFirstCrossingLowHealsWeakestAllyOnlyOnce(t *testing.T) {
	a := sampleSquad("a", TroopCav, 1000, 100, 120)
	b := sampleSquad("b", TroopCav, 1000, 100, 120)
	b.Side = 1
	b.Modifiers = map[string]float64{"heal_low": .2}
	c := sampleSquad("c", TroopCav, 1000, 100, 120)
	c.Side = 1
	c.Col = 1
	l := sampleLoop(a, b, c)
	u, v, w := l.units[0], l.units[1], l.units[2]
	v.hp = 400
	w.hp = 100
	l.applyDamage(u, v, 100, "閾值")
	if v.hp != 300 || w.hp != 300 {
		t.Fatalf("expected rescue of lower HP peer: %d %d", v.hp, w.hp)
	}
	v.hp = 400
	w.hp = 100
	l.applyDamage(u, v, 100, "再度越线")
	if w.hp != 100 {
		t.Fatal("advisor repeated a once-per-side rescue")
	}
}

func TestDecoyDoesNotActGrantKillRageOrEnterFinalRoster(t *testing.T) {
	a := sampleSquad("a", TroopShield, 1000, 100, 120)
	b := sampleSquad("b", TroopShield, 100, 10, 120)
	b.Side = 1
	l := sampleLoop(a, b)
	illusion := &runtimeUnit{cfg: SquadUnit{UnitID: "decoy", Side: 1, Troop: TroopShield}, hp: 1, decoyOwner: l.units[1]}
	l.units = append(l.units, illusion)
	illusion.x, illusion.y = l.units[1].x, l.units[1].y
	if nearby := l.basicTarget(l.units[0]); nearby != illusion {
		t.Fatal("overlapping illusion failed to draw a basic attack")
	}
	if selected := l.skillTarget(l.units[0]); selected == illusion {
		t.Fatal("a decoy became a primary skill target")
	}
	l.applyDamage(l.units[0], illusion, 1, "试算")
	if l.units[0].rage != 0 || len(l.result(0, "check").FinalUnits) != 2 {
		t.Fatal("decoy became a real kill or survivor")
	}
	l.units[1].hp = 0
	illusion.hp = 5
	if winner, reason, done := l.outcome(false); !done || winner != 0 || reason != "elimination" {
		t.Fatal("surviving decoy kept defeated side in battle")
	}
}

func TestHiddenEnemyNeedsVisiblePrimaryForTargetedUltimate(t *testing.T) {
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	rules.Loop.Field.TimeoutTicks = 1
	for _, generalID := range []int{1103, 1302} {
		a := sampleSquad("attacker", TroopCav, 10000, 1000, 150)
		a.GeneralID = generalID
		a.Stats[StatRageInit] = 1000
		b := sampleSquad("lumeng", TroopCav, 10000, 100, 120)
		b.GeneralID = 6304
		result := SimulateWithRules(BattleRequest{Seed: 1, SceneType: "arena", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}, rules)
		for _, event := range result.Events {
			if event.ActorID == a.UnitID && (event.Type == "cast" || event.TargetID == a.UnitID && event.Damage > 0) {
				t.Fatalf("%d selected its own squad in place of a hidden primary: %+v", generalID, event)
			}
		}
		if result.FinalUnits[0].Rage != 1000 {
			t.Fatalf("%d lost rage waiting for a visible enemy", generalID)
		}
	}
}

func TestExplicitCommanderTargetsAndLegacyFallback(t *testing.T) {
	first := sampleSquad("first", TroopSpear, 1000, 100, 150)
	leader := sampleSquad("chosen", TroopArcher, 1000, 100, 150)
	leader.Col = 3
	leader.IsCommander = true
	foe := sampleSquad("foe", TroopCav, 1000, 100, 150)
	foe.Side = 1
	first.Modifiers = map[string]float64{"bandit_rage": 130, "first_disarm": 40, "first_ult_pen": .6}
	leader.Modifiers = first.Modifiers
	l := sampleLoop(leader, foe, first)
	l.req.Terrain = "bandit"
	c, enemy, ordinary := l.units[0], l.units[1], l.units[2]
	l.fx.teamOpeningExtras()
	if c.rage != 130 || ordinary.rage != 0 {
		t.Fatalf("opening rage went to the wrong slot: %v/%v", c.rage, ordinary.rage)
	}
	enemy.rage = 200
	l.fx.hit(ordinary, enemy, 20, true, false, false, false)
	if enemy.rage != 200 {
		t.Fatal("non-commander triggered first_disarm")
	}
	l.fx.hit(c, enemy, 20, true, false, false, false)
	l.fx.hit(c, enemy, 20, true, false, false, false)
	if enemy.rage != 160 {
		t.Fatalf("commander's first hit should disarm once: %v", enemy.rage)
	}
	c.castCount = 1
	ordinary.castCount = 1
	i, j := DamageInput{SkillRatio: 1}, DamageInput{SkillRatio: 1}
	l.growthStrike(c, enemy, &i, true, true)
	l.growthStrike(ordinary, enemy, &j, true, true)
	if i.Attacker[StatArmorPen] != .6 || j.Attacker[StatArmorPen] != 0 {
		t.Fatal("first ultimate penetration not scoped to commander")
	}
	c.hp = 0
	l.fx.teamOpeningExtras()
	if ordinary.rage != 0 || l.commander(0) != c {
		t.Fatal("command wrongly transferred when the officer fell")
	}
	c.cfg.IsCommander = false
	if l.commander(0) != ordinary {
		t.Fatal("unmarked lineup must select lowest occupied slot, not first array element")
	}
}

func TestAreaUltimateCanStillHitHiddenEnemy(t *testing.T) {
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	rules.Loop.Field.TimeoutTicks = 1
	a := sampleSquad("cao", TroopShield, 10000, 1000, 150)
	a.GeneralID = 6101
	a.Stats[StatRageInit] = 1000
	b := sampleSquad("lumeng", TroopCav, 10000, 100, 120)
	b.GeneralID = 6304
	result := SimulateWithRules(BattleRequest{Seed: 1, SceneType: "arena", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}, rules)
	for _, ev := range result.Events {
		if ev.ActorID == "cao" && ev.TargetID == "lumeng" && ev.Type == "skill" && ev.Damage > 0 {
			return
		}
	}
	t.Fatal("all-enemy ultimate failed against concealed enemy")
}
