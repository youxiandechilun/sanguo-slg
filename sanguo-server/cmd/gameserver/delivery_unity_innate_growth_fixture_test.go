package main

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestPrepareDeliveryUnityInnateGrowth(t *testing.T) {
	if os.Getenv("SANGUO_TEST_INNATE_EXPORT_UNITY") != "1" {
		t.Skip("set SANGUO_TEST_INNATE_EXPORT_UNITY to prepare the private Unity growth fixtures")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_INNATE_", "http://127.0.0.1:18127", "sanguo_delivery_innate_test")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var original time.Time
	if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=1001").Scan(&original); err != nil {
		t.Fatal(err)
	}
	opening := clock.DayStart(clock.Now()).AddDate(0, 0, -11).UTC()
	if !opening.Equal(original) {
		result, err := db.ExecContext(ctx, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", opening, original)
		checkFixtureRows(t, result, err, 1)
		t.Cleanup(func() {
			if !t.Failed() {
				return
			}
			restore, release := context.WithTimeout(context.Background(), 5*time.Second)
			defer release()
			result, err := db.ExecContext(restore, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", original, opening)
			checkFixtureRows(t, result, err, 1)
		})
	}
	const id = 3401
	assets, _ := openDeliverySpecialAssets(t, db)
	for _, fixture := range []struct {
		key, name  string
		material   []inventory.Delta
		operations []growth.OperationRequest
		verify     func(*testing.T, *growth.Hero)
		expected   map[string]any
	}{
		{
			key: "uiref", name: "unity-18127-refinement.json",
			material: []inventory.Delta{{Asset: "equip_stone", Amount: 1000}, {Asset: "refine_iron", Amount: 500}},
			operations: []growth.OperationRequest{
				{RequestID: "unity-refine-five", ModuleID: 8, Action: "upgrade", Slot: "weapon", TargetRank: 5},
				{RequestID: "unity-refine-green", ModuleID: 8, Action: "promote", Slot: "weapon"},
			},
			verify: func(t *testing.T, hero *growth.Hero) {
				piece := hero.Equipment["weapon"]
				if piece.Quality != "green" || piece.Refine != 5 || piece.InstanceID != "" {
					t.Fatalf("fixture weapon is not green innate refinement 5: %+v", piece)
				}
			},
			expected: map[string]any{"module_id": 8, "slot": "weapon", "refinement": 5, "quality": "green", "target_quality": "blue",
				"expected_spend": map[string]int{"equip_stone": 80, "refine_iron": 25}},
		},
		{
			key: "uijade", name: "unity-18127-jade.json",
			material: []inventory.Delta{{Asset: "gem_polish_dust", Amount: 100}, {Asset: "copper", Amount: 50000}},
			verify: func(t *testing.T, hero *growth.Hero) {
				if len(hero.GemSlots) != 0 || len(hero.Gems) != 0 {
					t.Fatal("fixture jade slot should start with the config-defined free defaults")
				}
			},
			expected: map[string]any{"module_id": 10, "slot": "1", "initial_type": "ruby", "initial_level": 1, "target_level": 2,
				"target_type": "amber", "expected_spend": map[string]int{"gem_polish_dust": 2, "copper": 1060}, "shape_switch_cost": 0},
		},
		{
			key: "uiseal", name: "unity-18127-seal.json",
			material: []inventory.Delta{{Asset: "seal_shard", Amount: 600}, {Asset: "jade_powder", Amount: 400}},
			operations: []growth.OperationRequest{
				{RequestID: "unity-seal-ten", ModuleID: 12, Action: "upgrade", TargetRank: 10},
			},
			verify: func(t *testing.T, hero *growth.Hero) {
				if hero.SealID != "tiger" || hero.SealRank != 10 || hero.SealInstanceID != "" {
					t.Fatal("fixture seal must be innate Tiger Seal at level 10")
				}
			},
			expected: map[string]any{"module_id": 12, "initial_shape": "tiger", "initial_level": 10, "initial_stage": 1,
				"target_shape": "jade", "target_level": 11, "target_stage": 2, "expected_spend": map[string]int{"seal_shard": 70, "jade_powder": 40},
				"shape_switch_cost": 0},
		},
	} {
		t.Run(fixture.key, func(t *testing.T) {
			player, credentials, card := createDeliveryRole(t, base, 1001, fixture.key)
			seedDeliveryDailyRole(t, db, card.Role, 25, 0, nil)
			readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "unity-innate-trial"})
			player.post("recruit.draw", recruit.DrawRequest{RequestID: "unity-innate-first-draw", HallID: recruit.NormalHall, DrawCount: 1,
				PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
			if err := assets.ApplyWithReason(ctx, card.Role, "unity-innate-material-fixture", "delivery.fixture", fixture.material); err != nil {
				t.Fatal(err)
			}
			for _, operation := range fixture.operations {
				operation.GeneralID = id
				operation.ExpectedVersion = readInnate(t, player, id).Version
				player.post("growth.apply", operation).decode(t, http.StatusOK, 0, nil)
			}
			player = reloginTutorialRole(t, player, credentials, card)
			state := readInnate(t, player, id)
			if state.State.Hero == nil || state.State.Account.ServerDay != 12 {
				t.Fatal("fixture needs the tutorial general and realm day 12")
			}
			fixture.verify(t, state.State.Hero)
			wallet := player.balances(t)
			before := make(map[string]int64, len(fixture.material))
			for _, line := range fixture.material {
				before[line.Asset] = wallet[line.Asset]
			}
			fixture.expected["initial_balances"] = before
			fixture.expected["general_id"] = id
			fixture.expected["server_day"] = state.State.Account.ServerDay
			fixture.expected["original_opened_at_utc"] = original.UTC().Format(time.RFC3339Nano)
			exportDeliveryWindowsRole(t, fixture.name, player, credentials, card, fixture.expected)
			t.Logf("official role %d opened module %v on day %d with expected pre-action balances %v", card.RoleID,
				fixture.expected["module_id"], state.State.Account.ServerDay, before)
		})
	}
}
