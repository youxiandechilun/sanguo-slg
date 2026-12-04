package main

import (
	"net/http"
	"os"
	"testing"

	"sanguo-server/internal/pve"
)

func TestRealDeliveryUnityDailyPVE(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_DAILY_PVE") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_DAILY_PVE to run the isolated Unity scenario")
	}
	const address = "http://127.0.0.1:18090"
	const fixture = "unity-18090-daily-pve.json"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PROFILE_", address, "sanguo_delivery_profile_test")
	player, login, card := createDeliveryRole(t, base, 1001, "uidail")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, player, "unity-daily-pve-team", 6, 6401)
	for stage := 1; stage <= 10; stage++ {
		ref := ""
		if stage == 8 {
			ref = readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "start", Stage: 8,
				RequestID: "unity-daily-pve-terrain"}).Reference
		}
		clearTutorialCampaignStage(t, player, stage, ref)
	}
	exportDeliveryWindowsRole(t, fixture, player, login, card, map[string]any{"main_clears": 10})
	runDeliveryUnitySeason(t, address, fixture, "DailyPveUsesFormalChallengeSweepTowerAndQuickAfk", "batch2-daily-pve-ui-formal.xml")
	player = reloginTutorialRole(t, player, login, card)
	for _, command := range []pve.Command{{Mode: "daily", Action: "list"}, {Mode: "tower", Action: "status"}, {Mode: "afk", Action: "status"}} {
		player.post("pve.command", command).decode(t, http.StatusOK, 0, nil)
	}
	t.Log("natural-time official town entry exercised daily challenge and sweep, elite challenge, tower battle, quick afk, and arena practice; read APIs remained available after formal relogin")
}
