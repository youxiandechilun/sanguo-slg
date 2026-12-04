package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
)

func TestRealDeliveryCommercialActivityPanels(t *testing.T) {
	const target = "http://127.0.0.1:18092"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PANELS_", target, "sanguo_delivery_batch6_panels_test")
	player, login, card := createDeliveryRole(t, base, 1001, "uicomm")
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401})
	saveDeliveryFormation(t, player, "liveops-panels-formation", 1, 6401)
	for stage := 1; stage <= 5; stage++ {
		clearTutorialCampaignStage(t, player, stage, "")
	}
	deps := newDeliverySeasonDependencies(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := deps.assets.ApplyWithReason(ctx, card.Role, "delivery:liveops-panels-funds", "delivery.fixture",
		[]inventory.Delta{{Asset: "copper", Amount: 22500}, {Asset: "sandtable_merit", Amount: 24}}); err != nil {
		t.Fatal(err)
	}
	t.Log("isolated Unity role received 22500 copper and 24 sandtable merit as spendable fixture balances")

	find := func(status deliveryCommercialStatus, kind, key string, tier, day int) deliveryCommercialClaim {
		t.Helper()
		index := slices.IndexFunc(status.Claims, func(row deliveryCommercialClaim) bool {
			return row.Kind == kind && row.Key == key && row.Tier == tier && row.Day == day
		})
		if index < 0 {
			t.Fatalf("missing commercial claim read model: %s %s %d %d", kind, key, tier, day)
		}
		return status.Claims[index]
	}
	before := readDeliveryCommercialStatus(t, player)
	if find(before, "vip", "", 1, 0).Claimable || find(before, "card", "silver_card", 0, 0).Claimable ||
		find(before, "first", "", 1, 0).Claimable || find(before, "fund", "", 20, 0).Claimable {
		t.Fatal("an unpaid role can claim an unreached commercial reward")
	}
	for _, row := range []struct {
		sku   string
		price int64
	}{{"jade_6", 600}, {"silver_card", 3000}} {
		notice := newDeliveryPaymentNotice(card.Role, "panels-"+row.sku, row.sku, row.price)
		sendDeliveryPaymentNotice(t, base, notice).decode(t, http.StatusOK, 0, nil)
	}
	status := readDeliveryCommercialStatus(t, player)
	if status.VIP.Level != 2 || status.NetPaidFen != 3600 || !find(status, "vip", "", 1, 0).Claimable ||
		!find(status, "card", "silver_card", 0, 0).Claimable || !find(status, "first", "", 1, 0).Claimable ||
		!find(status, "first_day", "", 1, 1).Claimable || find(status, "first_day", "", 1, 2).Claimable {
		t.Fatal("commercial read model did not reflect the actual payment and first-day entitlements")
	}
	rewardDeliveryCommercial(t, player, liveops.CommercialCommand{Action: "claim", Kind: "first_day", Tier: 1, Day: 1, RequestID: "liveops-panels-first-day"},
		[]inventory.Delta{{Asset: "gold", Amount: 100}})
	player = reloginTutorialRole(t, player, login, card)
	claimed := find(readDeliveryCommercialStatus(t, player), "first_day", "", 1, 1)
	if claimed.Claimable || !claimed.Claimed {
		t.Fatal("claimed first-day reward did not restore after a formal login")
	}
	var online struct {
		MaxStep int64 `json:"max_step_seconds"`
	}
	raw, err := json.Marshal(deliveryActivityView(t, player, "daily_online_welfare").Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &online); err != nil || online.MaxStep != 60 {
		t.Fatalf("activity list did not return the published online heartbeat cap: %d, %v", online.MaxStep, err)
	}
	t.Logf("real platform-order fixture: unpaid rewards locked, 3600 fen signed payment, VIP2, silver daily claimable, first followup restored claimed; activity max heartbeat step=%ds", online.MaxStep)
	exportDeliveryWindowsRole(t, "unity-18092-liveops-panels.json", player, login, card, map[string]any{"vip": 2, "main_clears": 5})
}
