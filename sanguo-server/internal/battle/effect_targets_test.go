package battle

import (
	"fmt"
	"slices"
	"testing"
)

func TestTargetBuffersPreserveOrderDuringNestedSelection(t *testing.T) {
	owner := &runtimeUnit{hp: 1}
	primary := &runtimeUnit{cfg: SquadUnit{UnitID: "primary", Side: 1, Row: 1, Col: 3}, hp: 1, x: 10}
	first := &runtimeUnit{cfg: SquadUnit{UnitID: "equal", Side: 1, Row: 1, Col: 2}, hp: 1, x: 11}
	second := *first
	otherLane := &runtimeUnit{cfg: SquadUnit{UnitID: "nearby", Side: 1, Row: 0, Col: 3}, hp: 1, x: 10}
	effects := newEffectRuntime(&battleLoop{units: []*runtimeUnit{owner, first, otherLane, &second, primary}})

	var outer, inner [targetScratchSize]*runtimeUnit
	adjacent := effects.targetsInto(outer[:0], owner, primary, equippedRule{abilityRule: abilityRule{Target: "enemy_and_adjacent"}})
	lane := effects.targetsInto(inner[:0], owner, primary, equippedRule{abilityRule: abilityRule{Target: "enemy_lane"}})
	if !slices.Equal(lane, []*runtimeUnit{primary, first, &second}) {
		t.Fatal("same-lane targets did not preserve the original order of equal units")
	}
	if !slices.Equal(adjacent, []*runtimeUnit{primary, first}) {
		t.Fatal("nested selection changed the snapshot of adjacent targets")
	}
}

func TestTargetBuffersAllowLargerGroups(t *testing.T) {
	owner := &runtimeUnit{hp: 1}
	loop := &battleLoop{units: []*runtimeUnit{owner}}
	want := make([]*runtimeUnit, targetScratchSize+3)
	for i := len(want) - 1; i >= 0; i-- {
		unit := &runtimeUnit{cfg: SquadUnit{UnitID: fmt.Sprintf("%02d", i), Side: 1}, hp: 1}
		want[i] = unit
		loop.units = append(loop.units, unit)
	}
	var scratch [targetScratchSize]*runtimeUnit
	effects := newEffectRuntime(loop)
	got := effects.targetsInto(scratch[:0], owner, nil, equippedRule{abilityRule: abilityRule{Target: "enemy_cycle"}})
	if !slices.Equal(got, want) {
		t.Fatalf("larger group selected %d units with incorrect membership or order, want %d", len(got), len(want))
	}
}
