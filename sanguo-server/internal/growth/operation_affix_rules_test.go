package growth

import (
	"errors"
	"reflect"
	"testing"

	"sanguo-server/internal/inventory"
)

func washTestState(vip int) OperationState {
	s := testOperationState()
	s.Account.VIP = vip
	piece := Piece{Quality: "purple", Affixes: []Affix{{Stat: "HP", Tier: 1}, {Stat: "ATK", Tier: 1}}}
	s.Hero.Equipment = map[string]Piece{"helm": piece}
	return s
}

func TestWashVIPDiscountAndPityUseConfiguredThresholds(t *testing.T) {
	r := productionOperationRules(t)
	affixID := innateEquipmentAffixKey(3401, "helm")
	key := idKey(9, affixID)
	req := OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm", KeepSlots: []int{1, 2}}
	for _, tc := range []struct {
		vip, pity, wantedTier int
		cost                  int64
	}{
		{8, 79, 1, 20}, {9, 79, 1, 17}, {12, 79, 1, 17}, {13, 79, 5, 17}, {18, 95, 5, 17},
	} {
		state := washTestState(tc.vip)
		state.Ranks[key] = tc.pity
		plan, err := r.Plan(&state, req)
		if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "wash_stone", Amount: -tc.cost}) {
			t.Fatalf("VIP%d quote %+v %v", tc.vip, plan, err)
		}
		got := state.PendingAffixes[affixID]
		if len(got) != 4 || got[2].Tier != tc.wantedTier || got[0].Stat != "HP" || got[1].Stat != "ATK" {
			t.Fatalf("VIP%d grant with prior pity %d: %+v", tc.vip, tc.pity, got)
		}
		if (tc.wantedTier == 5) != (state.Ranks[key] == 0) {
			t.Fatalf("VIP%d pity is %d", tc.vip, state.Ranks[key])
		}
	}
}

func TestWashBatchRequiresVIPAndExactSelection(t *testing.T) {
	r := productionOperationRules(t)
	affixID := innateEquipmentAffixKey(3401, "helm")
	low := washTestState(4)
	req := OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm", Count: 10}
	if _, err := r.Plan(&low, req); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("batch permitted at VIP4: %v", err)
	}
	state := washTestState(5)
	plan, err := r.Plan(&state, req)
	if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "wash_stone", Amount: -100}) || len(state.PendingAffixes[affixID]) != 40 {
		t.Fatalf("VIP5 batch %+v, %v", plan, err)
	}
	accept := OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "accept", Slot: "helm"}
	if _, err := r.Plan(&state, accept); !errors.Is(err, ErrOperationInvalid) {
		t.Fatalf("batch without explicit selection: %v", err)
	}
	selected := state.PendingAffixes[affixID][24:28]
	accept.Choice = 7
	if _, err := r.Plan(&state, accept); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state.Hero.Equipment["helm"].Affixes, selected) || len(state.PendingAffixes[affixID]) != 0 {
		t.Fatal("the selected preview did not replace the original affixes")
	}
}
