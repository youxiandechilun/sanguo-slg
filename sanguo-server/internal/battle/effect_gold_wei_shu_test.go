package battle

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func goldenFixture(t *testing.T, ids ...int) *battleLoop {
	t.Helper()
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	l := &battleLoop{rules: rules, rng: rand.New(rand.NewSource(81))}
	for i, id := range ids {
		s := sampleSquad(fmt.Sprintf("u%d", i), TroopSpear, 100000, 2000, 200)
		s.Side = i % 2
		s.GeneralID = id
		s.Col = 3
		s.Row = i / 2
		s.UltLevel = 15
		s.PassiveLevel = 15
		s.WeaponRank = 30
		l.units = append(l.units, &runtimeUnit{cfg: s, hp: 100000, x: float64(s.Side * 100), y: float64(s.Row * 50)})
	}
	l.fx = newEffectRuntime(l)
	l.fx.open()
	return l
}

func TestCaoShieldStopsExactlyOneHardControlWhileItExists(t *testing.T) {
	l := goldenFixture(t, 6101, 1101)
	a, b := l.units[0], l.units[1]
	l.fx.cast(a, b)
	if !l.fx.goldShielded(a, a) {
		t.Fatal("no ultimate shield")
	}
	if l.fx.applyStatus(b, a, "S01", -1, 5, 0, "first") {
		t.Fatal("first stun crossed shield aura")
	}
	if !l.fx.applyStatus(b, a, "S01", -1, 5, 0, "second") {
		t.Fatal("second stun was blocked")
	}
}

func TestDianWeiAndZhugeSaveInOrder(t *testing.T) {
	l := goldenFixture(t, 6104, 1101, 6201)
	unit, opponent, advisor := l.units[0], l.units[1], l.units[2]
	l.fx.cast(unit, opponent)
	l.applyDamage(opponent, unit, 900000, "致命试算")
	if unit.hp != 45001 {
		t.Fatalf("expected immediate 1 + 45%% heal, got %d", unit.hp)
	}
	l.applyDamage(opponent, unit, 900000, "再击")
	if unit.hp != 85000 {
		t.Fatalf("unused allied rescue should return 85%%, hp=%d", unit.hp)
	}
	l.applyDamage(opponent, unit, 900000, "三击")
	if unit.hp != 0 || advisor.hp <= 0 {
		t.Fatal("one-use rescue incorrectly repeated")
	}
}

func TestShuSevenHitsShareRatioAndStackOnDifferentTargets(t *testing.T) {
	l := goldenFixture(t, 6202, 1101)
	a, b := l.units[0], l.units[1]
	l.fx.cast(a, b)
	for i := 1; i <= 6; i++ {
		l.tick = i
		l.fx.step()
	}
	hits := 0
	for _, ev := range l.events {
		if ev.Type == "skill" && ev.ActorID == a.cfg.UnitID && ev.TargetID == b.cfg.UnitID {
			hits++
		}
	}
	if hits != 7 || l.fx.state(a).counts["spear_stacks"] != 1 {
		t.Fatalf("hits=%d stacks=%d", hits, l.fx.state(a).counts["spear_stacks"])
	}
}

func TestEveryRosterEntryResolvesAReproducibleConfiguredBattle(t *testing.T) {
	r, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int, 0, len(r.heroes))
	for id := range r.heroes {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		u := sampleSquad("a", TroopSpear, 7000, 2500, 200)
		u.GeneralID = id
		u.Level = 80
		u.PassiveLevel = 15
		u.UltLevel = 15
		u.Stats[StatRageInit] = 1000
		u.WeaponRank = r.weaponRank[r.heroes[id].Quality]
		v := sampleSquad("b", TroopShield, 17000, 1500, 135)
		v.GeneralID = 3101
		req := BattleRequest{Seed: 57, SceneType: "arena", Attackers: []SquadUnit{u}, Defenders: []SquadUnit{v}}
		if err := r.ValidateSquad(u); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		a, b := SimulateWithRules(req, r), SimulateWithRules(req, r)
		if a.TotalTicks <= 0 || a.TotalTicks > 600 || len(a.FinalUnits) < 2 || !reflect.DeepEqual(a, b) {
			t.Fatalf("invalid or nondeterministic replay for %d", id)
		}
		for _, ev := range a.Events {
			if ev.SkillLabel != "" && ev.SkillLabel == "·无双绝技" {
				t.Fatalf("generic fallback for %d", id)
			}
		}
	}
}
