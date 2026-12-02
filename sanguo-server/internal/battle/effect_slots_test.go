package battle

import "testing"

func TestRemovedEffectSlotRemainsReadableUntilNextFrame(t *testing.T) {
	rules := loadTestAbilities(t)
	l := profileLoop(rules, BattleRequest{}, testProfileUnit(1101, "source", 0), testProfileUnit(1201, "target", 1))
	source, target := l.units[0], l.units[1]
	e := l.fx
	l.tick = 1
	e.put(target, &effectInstance{key: "test_dot", label: "old", source: source, power: 10, until: 30, period: 10, next: 11})
	state := e.state(target)
	snapshot := state.active[0]
	e.put(target, &effectInstance{key: "test_dot", label: "new", source: source, power: 20, until: 35, period: 10, next: 15})
	refreshed := state.active[0]
	if snapshot == refreshed || snapshot.label != "old" || snapshot.next != 11 || snapshot.power != 10 {
		t.Fatal("refresh changed a pending DOT snapshot")
	}
	l.tick = 11
	e.step()
	if target.hp != int64(target.cfg.Stats[StatHP]) {
		t.Fatal("a removed DOT still dealt damage")
	}
	e.put(target, &effectInstance{key: "reused", source: source, until: 30})
	if state.active[len(state.active)-1] != snapshot || refreshed.label != "new" || refreshed.next != 15 {
		t.Fatal("retired slot did not recycle independently of the active DOT")
	}
}
