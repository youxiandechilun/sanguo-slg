package battle

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"testing"
)

func qunFixture(t *testing.T, id int, weapon bool, count int) (*battleLoop, *runtimeUnit, []*runtimeUnit) {
	t.Helper()
	r, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	l := &battleLoop{rules: r, rng: rand.New(rand.NewSource(815)), tick: 1}
	l.fx = newEffectRuntime(l)
	makeUnit := func(gid, side, i int) *runtimeUnit {
		st := StatBlock{StatHP: 100000, StatATK: 250, StatDEF: 60, StatSPD: 110, StatCritDmg: 1.5}
		s := SquadUnit{UnitID: fmt.Sprintf("%d-%d", side, i), Side: side, Row: i % 3, Col: 1 + i%3, GeneralID: gid, Stats: st, Level: 30, Troop: TroopSpear, UltLevel: 15, PassiveLevel: 15}
		return &runtimeUnit{cfg: s, hp: 100000, x: float64(side * 600), y: float64(i * 100)}
	}
	a := makeUnit(id, 0, 0)
	if weapon {
		a.cfg.WeaponRank = 30
	}
	l.units = append(l.units, a)
	targets := make([]*runtimeUnit, count)
	for i := range targets {
		targets[i] = makeUnit(0, 1, i)
		l.units = append(l.units, targets[i])
	}
	if err := r.ValidateSquad(a.cfg); err != nil {
		t.Fatal(err)
	}
	l.fx.open()
	return l, a, targets
}
func TestQun6401LethalLockRageAndOneUse(t *testing.T) {
	l, a, enemies := qunFixture(t, 6401, true, 1)
	l.applyDamage(enemies[0], a, a.hp*2, "cross")
	if a.hp != 1 || !l.fx.status(a, "S13") || a.rage != 1000 || l.fx.state(a).counts["qun_rage_queued"] != 1 {
		t.Fatalf("lock/rage hp=%d rage=%g", a.hp, a.rage)
	}
	l.tick += 61
	l.fx.step()
	l.applyDamage(enemies[0], a, 99, "again")
	if a.hp != 0 {
		t.Fatal("repeat lock escaped death")
	}
}
func TestQun6402CharmAffectsHighestThenAuraEnds(t *testing.T) {
	l, a, es := qunFixture(t, 6402, true, 3)
	l.fx.trigger(a, "ultimate_cast", es[1], 0)
	got := false
	for _, e := range l.events {
		if e.Crit && e.ActorID == es[0].cfg.UnitID && e.ActorID != e.TargetID {
			got = true
		}
	}
	if !got {
		t.Fatalf("charmed attack missing: %+v", l.events)
	}
	t0 := es[0]
	t0.rage = 180
	a.rage = 0
	l.fx.trigger(a, "enemy_ultimate_end", t0, 0)
	if a.rage != 180 || t0.rage != 0 {
		t.Fatal("rage steal did not conserve")
	}
	l.applyDamage(t0, a, a.hp+1, "kill")
	for _, tar := range es {
		if l.fx.flagValue(tar, "qun_weakness") != 0 {
			t.Fatal("aura survived caster")
		}
	}
}
func TestQun6403DecoyReplacementExpiryAndRevenge(t *testing.T) {
	l, a, es := qunFixture(t, 6403, true, 2)
	e := l.fx
	enemy := es[0]
	enemy.rage = 600
	e.trigger(a, "own_ultimate_end", nil, 0)
	if len(l.units) != 5 || l.units[3].hp != 70000 || l.units[3].decoyOwner != a {
		t.Fatal("incorrect decoy creation")
	}
	d := l.units[3]
	l.applyDamage(enemy, d, d.hp+1, "击破分身")
	if !e.status(enemy, "S01") || enemy.rage != 250 {
		t.Fatalf("killer got rage %g", enemy.rage)
	}
	before := enemy.rage
	e.trigger(a, "own_ultimate_end", nil, 0)
	if l.units[4].hp != 0 || enemy.rage != before {
		t.Fatal("replaced decoy triggered revenge")
	}
	l.tick += 80
	e.step()
	for _, u := range l.units {
		if u.decoyOwner != nil && u.hp != 0 {
			t.Fatal("expired decoy stayed")
		}
	}
}
func TestQun6404RainTwelveBoltsAndNoRepeatBasic(t *testing.T) {
	for _, weapon := range []bool{false, true} {
		l, a, es := qunFixture(t, 6404, weapon, 3)
		l.req.Terrain = "flood"
		e := l.fx
		e.trigger(a, "own_ultimate_begin", es[0], 0)
		e.trigger(a, "ultimate_cast", es[0], 0)
		for step := 0; step < 12; step++ {
			l.tick++
			e.step()
		}
		hits := 0
		for _, ev := range l.events {
			if ev.Type == "skill" && ev.ActorID == a.cfg.UnitID && ev.Damage > 0 {
				hits++
			}
		}
		want := 9
		if weapon {
			want = 12
		}
		if hits != want {
			t.Fatalf("weapon=%v got %d bolts, want %d", weapon, hits, want)
		}
	}
}
func TestQun6405LethalGuardEndsOnSameTick(t *testing.T) {
	l, a, es := qunFixture(t, 6405, true, 1)
	ally := &runtimeUnit{cfg: SquadUnit{UnitID: "ally", Side: 0, Stats: StatBlock{StatHP: 1000, StatATK: 10}}, hp: 1000}
	l.units = append(l.units, ally)
	l.applyDamage(es[0], ally, 5000, "一")
	if ally.hp != 1 {
		t.Fatalf("first hit: %d", ally.hp)
	}
	l.applyDamage(es[0], ally, 50, "二")
	if ally.hp != 0 {
		t.Fatal("same-tick second lethal guarded")
	}
	a.hp = 90000
	l.fx.trigger(a, "ultimate_cast", es[0], 0)
	if a.hp <= 90000 {
		t.Fatal("team heal missing")
	}
	a.hp = int64(l.fx.stats(a)[StatHP])
	l.fx.trigger(a, "ultimate_cast", es[0], 0)
	shield := int64(0)
	for _, buff := range l.fx.state(a).active {
		shield += buff.shield
	}
	if shield <= 0 {
		t.Fatal("overheal shield missing")
	}
}
func TestQun6406DevourOnceAndBloodUsesActualLoss(t *testing.T) {
	l, a, es := qunFixture(t, 6406, true, 2)
	a.hp = 40000
	lost := es[0]
	l.applyDamage(a, lost, lost.hp*2, "die")
	if a.hp != 60000 || l.fx.stats(a)[StatATK] != 300 {
		t.Fatalf("devour: hp %d atk %g", a.hp, l.fx.stats(a)[StatATK])
	}
	l.fx.trigger(a, "any_real_squad_death", lost, 0)
	if a.hp != 60000 {
		t.Fatal("same death consumed twice")
	}
	l.fx.trigger(a, "ultimate_cast", es[1], 0)
	if es[1].hp >= 100000 || a.hp <= 60000 || l.fx.flagValue(es[1], "no_lifesteal") <= 0 || l.fx.qunPercentTaken(a) != .5 {
		t.Fatal("missing blood drain/weapon")
	}
}
