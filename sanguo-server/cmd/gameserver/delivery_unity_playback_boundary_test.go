package main

import (
	"net/http"
	"testing"

	"sanguo-server/internal/arena"
)

func TestPrepareDeliveryUnityLowPrivilegeReplay(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PLAYBACK_EDGE_", "http://127.0.0.1:18128", "sanguo_delivery_pair_bonds_test")
	player, credentials, role := createDeliveryRole(t, base, 1001, "uiply")
	roster := []int{1101, 1102, 1103, 1104, 1105, 1106}
	seedDeliveryDailyRole(t, db, role.Role, 25, 0, roster)
	saveDeliveryFormation(t, player, "unity-playback-edge-lineup", 6, 1101)
	result := doDeliveryHistoryArenaCommand(t, player, arena.Command{Action: "practice", RequestID: "unity-playback-edge-practice"})
	if !result.Practice || result.Replay == nil || result.Replay.TickRateHz != 10 || result.Replay.TotalTicks <= 35 || result.Presentation == nil {
		t.Fatal("the authenticated low-privilege practice must have a complete replay past the three-second boundary")
	}
	var reports arena.BattleReportList
	player.post("arena.reports", struct{}{}).decode(t, http.StatusOK, 0, &reports)
	if len(reports.Reports) != 1 || reports.Reports[0].Mode != "arena_practice" {
		t.Fatal("the new official role did not retain a practice report")
	}
	exportDeliveryWindowsRole(t, "unity-18128-low-privilege-replay.json", player, credentials, role, nil)
	t.Logf("formal VIP0 Lv25 practice report %d: %d authority ticks", reports.Reports[0].ID, result.Replay.TotalTicks)
}
