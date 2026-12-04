package main

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

func TestPrepareDeliveryUnityAFK(t *testing.T) {
	if os.Getenv("SANGUO_TEST_AFK_EXPORT_UNITY") != "1" {
		t.Skip("set SANGUO_TEST_AFK_EXPORT_UNITY to prepare the private Unity AFK fixture")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_AFK_", "http://127.0.0.1:18131", "sanguo_delivery_afk_test")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	player, credentials, card := createDeliveryRole(t, base, 1001, "uiafk")
	advanceDeliveryAFKCampaign(t, ctx, db, player, card.Role)
	activateDeliveryAFKVIP7(t, base, player, card.Role)
	deps := newDeliverySeasonDependencies(t, db)
	const startingGold int64 = 1000
	if gold := player.balances(t)["gold"]; gold != startingGold {
		if err := deps.assets.ApplyWithReason(ctx, card.Role, "unity-afk-gold-fixture", "delivery.fixture",
			[]inventory.Delta{{Asset: "gold", Amount: startingGold - gold}}); err != nil {
			t.Fatal(err)
		}
	}
	verifyDeliveryAFKSettlement(t, ctx, db, player, player, card.Role,
		pve.Command{Mode: "afk", Action: "quick", RequestID: "unity-afk-used-daily-free"},
		deliveryAFKReceipt{7200, 140, true, 0}, deliveryAFKGains(8415, 982))

	repo := pve.NewMySQLRepo(db, deps.ids)
	var baseline storedDeliveryAFKClock
	if err := repo.Transact(ctx, card.Role, func(tx context.Context) error {
		before, found, err := pve.LoadState[storedDeliveryAFKClock](tx, repo, card.Role, "afk", "clock")
		if err != nil {
			return err
		}
		if !found || before.Stage != 8 || before.QuickUsed != 1 || before.LastSecond <= 0 || before.Seconds >= 24*3600 {
			return pve.ErrLocked
		}
		// Preserve earned fractions and today's used attempt. Only the offline anchor is backdated.
		baseline = before
		before.LastSecond = clock.Now().Add(-26 * time.Hour).Unix()
		return pve.SaveState(tx, repo, card.Role, "afk", "clock", before)
	}); err != nil {
		t.Fatal(err)
	}
	player = reloginTutorialRole(t, player, credentials, card)
	status := readDeliveryAFK(t, player)
	wallet := player.balances(t)
	xp := deliveryAFKXP(t, ctx, db, card.Role)
	expected, expectedXP := expectedDeliveryAFKOffline(baseline.Credits, 24*3600-baseline.Seconds)
	if status.Stage != 8 || status.QuickUsed != 1 || status.QuickLimit != 6 || status.NextGold != 50 || status.QuickSeconds != 7200 ||
		status.Seconds != 24*3600 || status.Experience != expectedXP || !reflect.DeepEqual(status.Available, expected) || wallet["gold"] != startingGold {
		t.Fatalf("AFK fixture is missing its offline payout or first paid offer: %+v", status)
	}
	var afkReceipts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pve_receipts WHERE server_id=? AND origin_server_id=? AND role_id=? AND mode='afk'`,
		card.ServerID, card.OriginServerID, card.RoleID).Scan(&afkReceipts); err != nil || afkReceipts != 1 {
		t.Fatalf("fixture should keep only the free quick receipt, got %d: %v", afkReceipts, err)
	}

	const fixture = "unity-18131-afk.json"
	initial := map[string]int64{"gold": wallet["gold"], "copper": wallet["copper"], "expbook": wallet["expbook"], "account_exp": xp}
	exportDeliveryWindowsRole(t, fixture, player, credentials, card, map[string]any{
		"stage": status.Stage, "vip": 7, "business_day_shanghai": baseline.QuickDay, "quick_used": status.QuickUsed, "quick_limit": status.QuickLimit,
		"offline_seconds": status.Seconds, "offline_rewards": status.Available, "offline_account_exp": status.Experience,
		"quick_seconds": status.QuickSeconds, "first_paid_gold": status.NextGold, "next_gold_after_first_paid": 80,
		"initial_balances": initial, "expected_quick_rewards": deliveryAFKGains(8415, 982), "expected_quick_account_exp": 140,
		"expected_after_offline_and_first_paid": map[string]int64{
			"gold": wallet["gold"] - status.NextGold, "copper": wallet["copper"] + expected[0].Amount + 8415,
			"expbook": wallet["expbook"] + expected[1].Amount + 982, "account_exp": xp + expectedXP + 140,
		},
		"fixture_boundary": "backdated only the official stage-eight role's offline accumulator by 26 hours; only the real free quick receipt was consumed",
	})
	t.Logf("official role %d Shanghai day %d, validated %d offline seconds, rewards %+v, XP %d, initial assets %v, first price 50 then 80",
		card.RoleID, baseline.QuickDay, status.Seconds, status.Available, status.Experience, initial)
}
