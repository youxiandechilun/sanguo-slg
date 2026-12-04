package growth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"sanguo-server/internal/inventory"
)

func TestLegacyEquipmentSalvageRequiresFullLinkedInvestment(t *testing.T) {
	rules := productionOperationRules(t)
	weapon := Piece{InstanceID: "1234", Quality: "purple", Enhance: 2, Refine: 1,
		Affixes: []Affix{{Stat: "attack", Tier: 1, Roll: 1}}}
	helm := Piece{InstanceID: "5678", Quality: "purple"}
	item := PhysicalItem{ID: weapon.InstanceID, Kind: "equipment", ItemID: "purple_equip_weapon", Piece: weapon}

	makeReceipt := func(request OperationRequest, piece Piece, paid []inventory.Delta) growthReceipt {
		t.Helper()
		request.GeneralID = 3401
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		return growthReceipt{Hash: sha256.Sum256(body), Result: OperationResult{RequestID: request.RequestID,
			Version: request.ExpectedVersion + 1, Changes: paid,
			Hero: &Hero{GeneralID: request.GeneralID, Equipment: map[string]Piece{"weapon": piece, "helm": helm}}}}
	}
	firstPiece := weapon
	firstPiece.Enhance, firstPiece.Refine = 1, 0
	first := makeReceipt(OperationRequest{RequestID: "first", Action: "upgrade", Slot: "weapon", ModuleID: 7,
		InstanceID: weapon.InstanceID, TargetRank: 1, ExpectedVersion: 1}, firstPiece, []inventory.Delta{
		{Asset: "equip_stone", Amount: -15}, {Asset: inventory.Copper, Amount: -800},
	})
	second := makeReceipt(OperationRequest{RequestID: "second", Action: "upgrade", Slot: "weapon", ModuleID: 7,
		ExpectedVersion: 2}, weapon, []inventory.Delta{{Asset: "equip_stone", Amount: -20}, {Asset: inventory.Copper, Amount: -4757}})
	refined := makeReceipt(OperationRequest{RequestID: "refined", Action: "upgrade", Slot: "weapon", ModuleID: 8,
		TargetRank: 1, ExpectedVersion: 3}, weapon, []inventory.Delta{{Asset: "refine_iron", Amount: -8}})
	other := makeReceipt(OperationRequest{RequestID: "other-slot", Action: "wash", Slot: "helm", ModuleID: 9,
		InstanceID: helm.InstanceID, ExpectedVersion: 4}, weapon, []inventory.Delta{{Asset: "wash_stone", Amount: -10}})
	washed := makeReceipt(OperationRequest{RequestID: "washed", Action: "wash", Slot: "weapon", ModuleID: 9,
		InstanceID: weapon.InstanceID, Count: 1, KeepSlots: []int{2, 1}, ExpectedVersion: 5}, weapon,
		[]inventory.Delta{{Asset: "wash_stone", Amount: -20}})
	payments, err := rules.legacyEquipmentPayments(item, "weapon", []growthReceipt{washed, second, other, refined, first}, 0)
	want := []inventory.LegacyEquipmentPayment{
		legacyEquipmentPayment(first, "upgrade"), legacyEquipmentPayment(second, "upgrade"),
		legacyEquipmentPayment(refined, "upgrade"), legacyEquipmentPayment(washed, "wash"),
	}
	if err != nil || !reflect.DeepEqual(payments, want) {
		t.Fatalf("history should follow original rank coverage and the selected wash slot: %+v %v", payments, err)
	}
	if _, err = rules.legacyEquipmentPayments(item, "weapon", []growthReceipt{second, other, refined, washed}, 0); !errors.Is(err, inventory.ErrLegacyEquipmentUnverified) {
		t.Fatalf("the second rank receipt may not prove the first rank's cost: %v", err)
	}
	if _, err = rules.legacyEquipmentPayments(item, "weapon", []growthReceipt{first, second, refined, other}, 0); !errors.Is(err, inventory.ErrLegacyEquipmentUnverified) {
		t.Fatalf("the helm wash receipt may not prove the weapon's affixes: %v", err)
	}
}
