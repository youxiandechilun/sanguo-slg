package main

import (
	"net/http"
	"os"
	"slices"
	"strconv"
	"testing"

	"sanguo-server/internal/account"
	"sanguo-server/internal/arena"
	"sanguo-server/internal/formation"
)

func TestPrepareDeliveryUnityArenaRank(t *testing.T) {
	if os.Getenv("SANGUO_TEST_ARENA_RANK_EXPORT") != "1" {
		t.Skip("set SANGUO_TEST_ARENA_RANK_EXPORT to prepare ranks on the isolated native server")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_ARENA_RANK_", "http://127.0.0.1:18103", "sanguo_delivery_arena_ladder_test")
	var occupied int
	if err := db.QueryRow("SELECT COUNT(*) FROM arena_ladders WHERE server_id=1001").Scan(&occupied); err != nil || occupied != 0 {
		t.Fatalf("Unity arena fixture requires an unused ladder, found %d: %v", occupied, err)
	}

	var roles [3]deliverySeasonRole
	roster := []int{6401, 6101, 6201, 6301, 6102, 6202}
	for i, level := range [3]int{18, 120, 190} {
		c, login, card := createDeliveryRole(t, base, 1001, "uarena")
		roles[i] = deliverySeasonRole{c, login, card}
		seedDeliveryDailyRole(t, db, card.Role, level, 0, roster)
		if i == 0 {
			weakenDeliveryArenaFixture(t, db, card.Role, 10000, 6)
		}
		// Fast-forward fixture-only tutorial eligibility. The arena actions below use native authenticated routes.
		result, err := db.Exec("UPDATE players SET main_clears=15,main_stage_id=15,ftue_flags=31 WHERE player_id=? AND server_id=1001 AND origin_server_id=1001", card.RoleID)
		checkFixtureRows(t, result, err, 1)
		saveDeliveryFormation(t, c, "unity-arena-campaign-squad", 6, 6401)
		version := saveDeliveryArenaRankLineup(t, c, roster, "unity-arena-ranked-squad")
		c.post("formation.defense.publish", formation.PublishRequest{RequestID: "unity-arena-publish", Version: version}).
			decode(t, http.StatusOK, 0, nil)
		ranked := doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "enter", RequestID: "unity-arena-enter"})
		if ranked.Seat == nil || ranked.Seat.Rank != i+1 || ranked.Remaining != 5 {
			t.Fatalf("rank %d was not prepared with five attempts: seat=%+v attempts=%d", i+1, ranked.Seat, ranked.Remaining)
		}
	}

	for i, role := range roles[1:] {
		rank := i + 2
		c := reloginTutorialRole(t, role.route, role.login, role.card)
		var current account.Status
		c.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &current)
		hasArena := slices.ContainsFunc(current.Home, func(building account.Building) bool {
			return slices.ContainsFunc(building.Destinations, func(dest account.Destination) bool {
				return dest.ID == "arena" && dest.Unlocked
			})
		})
		if current.Tutorial.Step != "" || !hasArena {
			t.Fatalf("rank %d fixture cannot enter arena from the main city", rank)
		}
		refreshed := doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "refresh", RequestID: "unity-arena-fixture-validate-candidates"})
		if len(refreshed.Candidates) != i+1 {
			t.Fatalf("rank %d candidate count=%d", rank, len(refreshed.Candidates))
		}
		practice := doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "practice", RequestID: "unity-arena-fixture-practice"})
		var reports arena.BattleReportList
		c.post("arena.reports", struct{}{}).decode(t, http.StatusOK, 0, &reports)
		if !practice.Practice || practice.Replay == nil || len(reports.Reports) != 1 || reports.Reports[0].Mode != "arena_practice" {
			t.Fatalf("rank %d practice report is missing", rank)
		}
		t.Logf("Unity native role=%d rank=%d attempts=5 candidates=%d practice_report=%d, incumbent rank 1 role=%d",
			role.card.RoleID, rank, len(refreshed.Candidates), reports.Reports[0].ID, roles[0].card.RoleID)
		exportDeliveryWindowsRole(t, "unity-18103-arena-rank-"+strconv.Itoa(rank)+".json", c, role.login, role.card, map[string]any{
			"rank": rank, "remaining_attempts": 5, "candidate_count": i + 1,
			"incumbent_role_id":  strconv.FormatInt(roles[0].card.RoleID, 10),
			"practice_report_id": strconv.FormatInt(reports.Reports[0].ID, 10),
		})
	}
}
