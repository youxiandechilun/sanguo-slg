package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
)

func TestEquipmentSalvageUsesConfiguredQuantityAndReplaysAfterCatalogChange(t *testing.T) {
	ctx := context.Background()
	service, repo := testService(t)
	const purple = "purple_equip_weapon"
	const orange = "orange_equip_helm"
	const iron = "refine_iron"
	if err := service.Apply(ctx, testRole, "seed-equipment", []Delta{{purple, 4}, {orange, 2}}); err != nil {
		t.Fatal(err)
	}
	purpleRequest := SalvageRequest{Asset: purple, Quantity: 3}
	if err := service.Salvage(ctx, testRole, "purple", purpleRequest); err != nil {
		t.Fatal(err)
	}
	assertBalance(t, service, purple, 1)
	assertBalance(t, service, iron, 18)
	if err := service.Salvage(ctx, testRole, "orange", SalvageRequest{Asset: orange, Quantity: 2}); err != nil {
		t.Fatal(err)
	}
	assertBalance(t, service, orange, 0)
	assertBalance(t, service, iron, 50)

	changed := *service.catalog
	changed.equipmentSalvage = nil
	updated := NewService(repo, &changed)
	if err := updated.Salvage(ctx, testRole, "purple", purpleRequest); err != nil {
		t.Fatalf("replay after recipe removal: %v", err)
	}
	if err := updated.Salvage(ctx, testRole, "purple", SalvageRequest{Asset: purple, Quantity: 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed payload: %v", err)
	}
	assertBalance(t, service, purple, 1)
	assertBalance(t, service, iron, 50)
	bag := repo.state.roles[scope(testRole)]
	if len(bag.ledger) != 6 || len(bag.receipts) != 3 || len(bag.parcels) != 0 {
		t.Fatalf("unexpected salvage effects: ledger=%d receipts=%d parcels=%d", len(bag.ledger), len(bag.receipts), len(bag.parcels))
	}
}

func TestEquipmentSalvageFailuresLeaveInventoryAndReceiptUntouched(t *testing.T) {
	ctx := context.Background()
	service, repo := testService(t)
	const purple = "purple_equip_weapon"
	const blue = "blue_equip_weapon"
	const iron = "refine_iron"
	limit := service.catalog.stackLimit
	if err := service.Apply(ctx, testRole, "seed-full-bag", []Delta{{purple, 2}, {blue, 1}, {iron, limit - 5}}); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name string
		req  SalvageRequest
		want error
	}{
		{"non-equipment", SalvageRequest{Asset: iron, Quantity: 1}, ErrInvalid},
		{"no-recipe", SalvageRequest{Asset: blue, Quantity: 1}, ErrInvalid},
		{"zero-quantity", SalvageRequest{Asset: purple, Quantity: 0}, ErrInvalid},
		{"negative-quantity", SalvageRequest{Asset: purple, Quantity: math.MinInt64}, ErrInvalid},
		{"insufficient", SalvageRequest{Asset: purple, Quantity: 3}, ErrInsufficient},
		{"quantity-overflow", SalvageRequest{Asset: purple, Quantity: math.MaxInt64}, ErrOverflow},
		{"full-material-stack", SalvageRequest{Asset: purple, Quantity: 1}, ErrOverflow},
	} {
		t.Run(check.name, func(t *testing.T) {
			if err := service.Salvage(ctx, testRole, check.name, check.req); !errors.Is(err, check.want) {
				t.Fatalf("salvage error %v, want %v", err, check.want)
			}
			assertBalance(t, service, purple, 2)
			assertBalance(t, service, blue, 1)
			assertBalance(t, service, iron, limit-5)
			bag := repo.state.roles[scope(testRole)]
			if len(bag.ledger) != 3 || len(bag.receipts) != 1 || len(bag.parcels) != 0 {
				t.Fatalf("salvage rejection wrote inventory effects: ledger=%d receipts=%d parcels=%d", len(bag.ledger), len(bag.receipts), len(bag.parcels))
			}
		})
	}
	if err := service.Apply(ctx, testRole, "make-space", []Delta{{iron, -1}}); err != nil {
		t.Fatal(err)
	}
	if err := service.Salvage(ctx, testRole, "full-material-stack", SalvageRequest{Asset: purple, Quantity: 1}); err != nil {
		t.Fatalf("reuse request after making space: %v", err)
	}
	assertBalance(t, service, purple, 1)
	assertBalance(t, service, iron, limit)
}

func TestEquipmentSalvageCatalogRejectsInvalidRecipes(t *testing.T) {
	service, _ := testService(t)
	for _, check := range []struct {
		name string
		tier string
		raw  string
	}{
		{"empty", "purple", `[]`},
		{"unknown-tier", "unknown", `[{"item_id":"refine_iron","quantity":6}]`},
		{"non-material", "purple", `[{"item_id":"blue_equip_weapon","quantity":6}]`},
		{"zero-reward", "purple", `[{"item_id":"refine_iron","quantity":0}]`},
		{"duplicate", "purple", `[{"item_id":"refine_iron","quantity":6},{"item_id":"refine_iron","quantity":1}]`},
	} {
		t.Run(check.name, func(t *testing.T) {
			catalog := *service.catalog
			if err := catalog.loadEquipmentSalvage(map[string]json.RawMessage{check.tier: json.RawMessage(check.raw)}); err == nil {
				t.Fatal("invalid salvage recipe accepted")
			}
		})
	}
}
