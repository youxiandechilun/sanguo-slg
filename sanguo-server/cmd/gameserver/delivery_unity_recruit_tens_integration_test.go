package main

import (
	"context"
	"net/http"
	"testing"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealUnityRecruitTens(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_RECRUIT_UI_", "http://127.0.0.1:18128", "sanguo_delivery_pair_bonds_test")
	player, credentials, role := createDeliveryRole(t, base, 1001, "uirec")
	seedDeliveryDailyRole(t, db, role.Role, 30, 0, nil)
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "unity-recruit-trial"})
	player.post("recruit.draw", recruit.DrawRequest{HallID: recruit.NormalHall, DrawCount: 1, PaymentMethod: recruit.PayFree,
		TutorialTrigger: recruit.FirstSingle, RequestID: "unity-recruit-free-first"}).decode(t, http.StatusOK, 0, nil)
	assets, _ := openDeliverySpecialAssets(t, db)
	if err := assets.ApplyWithoutOverflow(context.Background(), role.Role, "delivery:unity-recruit-tokens", "delivery.fixture", []inventory.Delta{
		{Asset: "normal_recruit_token", Amount: 10}, {Asset: "advanced_recruit_token", Amount: 10},
	}); err != nil {
		t.Fatal(err)
	}
	before := player.balances(t)
	const fixture = "unity-18128-recruit-tens.json"
	exportDeliveryWindowsRole(t, fixture, player, credentials, role, nil)
	runDeliveryUnitySeason(t, player.base, fixture, "RecruitHallsDisplayBothOfficialTenDraws", "batch2-recruit-tens-formal.xml")
	player = reloginTutorialRole(t, player, credentials, role)
	after := player.balances(t)
	if after["normal_recruit_token"] != before["normal_recruit_token"]-10 ||
		after["advanced_recruit_token"] != before["advanced_recruit_token"]-10 ||
		after["gold"] != before["gold"] || after["copper"] != before["copper"] {
		t.Fatal("the actual two Unity offers did not spend their own ten tokens exactly once")
	}
	t.Log("both official Unity ten-draws spent 10 tokens of their own pool, displayed complete results and retained the wallet after relogin")
}
