package battle

import "testing"

func TestScheduledStrikesKeepInsertionOrderAndSkipDeadOwners(t *testing.T) {
	loop := &battleLoop{rules: loadTestAbilities(t), tick: 4}
	loop.fx = newEffectRuntime(loop)
	owner := &runtimeUnit{cfg: SquadUnit{UnitID: "owner"}, hp: 10}
	dead := &runtimeUnit{cfg: SquadUnit{UnitID: "dead"}}
	first := &runtimeUnit{cfg: SquadUnit{UnitID: "first"}, hp: 10}
	second := &runtimeUnit{cfg: SquadUnit{UnitID: "second"}, hp: 10}
	future := &runtimeUnit{cfg: SquadUnit{UnitID: "future"}, hp: 10}
	stale := &runtimeUnit{cfg: SquadUnit{UnitID: "stale"}, hp: 10}
	loop.fx.schedule(6, scheduledStrike{action: strikeDespawn, owner: owner, target: future})
	loop.fx.schedule(4, scheduledStrike{action: strikeDespawn, owner: owner, target: first})
	loop.fx.schedule(3, scheduledStrike{action: strikeDespawn, owner: owner, target: stale})
	loop.fx.schedule(4, scheduledStrike{action: strikeDirect, owner: dead, target: future, value: 1})
	loop.fx.schedule(4, scheduledStrike{action: strikeDespawn, owner: owner, target: second})
	loop.fx.step()
	if len(loop.events) != 2 || loop.events[0].TargetID != "first" || loop.events[1].TargetID != "second" || future.hp != 10 || stale.hp != 10 {
		t.Fatalf("scheduled events %+v, future HP %d, stale HP %d", loop.events, future.hp, stale.hp)
	}
	loop.tick = 6
	loop.fx.step()
	if len(loop.events) != 3 || loop.events[2].TargetID != "future" || len(loop.fx.queued) != 0 || stale.hp != 10 {
		t.Fatalf("future events %+v, queued %d, stale HP %d", loop.events, len(loop.fx.queued), stale.hp)
	}
}
