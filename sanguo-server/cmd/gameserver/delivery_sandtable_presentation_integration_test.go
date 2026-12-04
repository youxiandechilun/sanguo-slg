package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"testing"

	"sanguo-server/internal/sandtable"
)

func TestRealSandtableReportPresentation(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_SAND_REPORT_", "http://127.0.0.1:18091", "sanguo_delivery_batch6_arena_render_test")
	runDeliverySandtableSeason(t, base, db, func(run deliverySandtableRun) {
		player := run.roles[0]
		var reportID, mapID int64
		role := player.card.Role
		const findWonAssault = `
			SELECT r.id, m.id FROM sandtable_signups u
			JOIN sandtable_maps m ON m.server_id=u.server_id AND m.week_key=u.week_key AND m.shard_number=u.shard_number
			JOIN JSON_TABLE(CONVERT(m.body USING utf8mb4),'$.seats[*]' COLUMNS(
				seat FOR ORDINALITY, role_id BIGINT PATH '$.role.role_id', origin_id INT PATH '$.role.origin_server_id'
			)) s ON s.role_id=u.role_id AND s.origin_id=u.origin_server_id
			JOIN sandtable_reports r ON r.map_id=m.id
			JOIN JSON_TABLE(CONVERT(r.body USING utf8mb4),'$' COLUMNS(
				attacker TINYINT UNSIGNED PATH '$.attacker', defender TINYINT UNSIGNED PATH '$.defender',
				winner_side TINYINT PATH '$.replay.winner_side'
			)) detail ON detail.attacker=s.seat AND detail.defender>0 AND detail.winner_side=0
			WHERE u.origin_server_id=? AND u.role_id=? ORDER BY r.id DESC LIMIT 1`
		if err := db.QueryRow(findWonAssault, role.OriginServerID, role.RoleID).Scan(&reportID, &mapID); err != nil {
			t.Fatalf("find authentic sandtable assault for fixture role: %v", err)
		}
		read := sandtable.Command{Action: "report", ReportID: reportID}
		report := runDeliverySandtable(t, player.route, read).Report
		verifyDeliverySandtableInitialUnits(t, report)
		relogged := reloginTutorialRole(t, player.route, player.login, player.card)
		if reread := runDeliverySandtable(t, relogged, read).Report; !reflect.DeepEqual(reread, report) {
			t.Fatal("sandtable report presentation changed after login")
		}
		outsider, _, _ := createDeliveryRole(t, base, 1001, "sndout")
		outsider.post("sandtable.command", read).decode(t, http.StatusNotFound, 47004, nil)

		if os.Getenv("SANGUO_TEST_UNITY_SAND_REPORT") == "1" {
			const listen = "127.0.0.1:18117"
			const fixture = "unity-18117-sandtable-report.json"
			serveDeliveryUnityRealm(t, listen, base.base, run.harness.URL, run.clock, "sandtable.command")
			client := relogged
			client.base = "http://" + listen
			page := runDeliverySandtable(t, client, sandtable.Command{Action: "reports"}).Reports
			if page == nil || len(page.Entries) == 0 {
				t.Fatal("no formal sandtable reports to present")
			}
			visible := runDeliverySandtable(t, client, sandtable.Command{Action: "report", ReportID: page.Entries[0].ID}).Report
			verifyDeliverySandtableInitialUnits(t, visible)
			exportDeliveryWindowsRole(t, fixture, client, player.login, player.card, map[string]any{
				"replay_seed": strconv.FormatInt(visible.Replay.Seed, 10),
			})
			runDeliveryUnitySeason(t, client.base, fixture, "SandtableReportUsesFormalStatistics", "batch4-sandtable-report-formal-retest.xml")
			relogged = reloginTutorialRole(t, relogged, player.login, player.card)
		}

		_, ids := openDeliverySpecialAssets(t, db)
		repo := sandtable.NewMySQLRepo(db, ids)
		legacy := *report
		legacy.Presentation = nil
		if err := repo.SaveReport(context.Background(), &sandtable.ShardState{ID: mapID, Server: role.ServerID}, &legacy); err != nil {
			t.Fatal(err)
		}
		if decoded := runDeliverySandtable(t, relogged, sandtable.Command{Action: "report", ReportID: legacy.ID}).Report; !reflect.DeepEqual(decoded, &legacy) {
			t.Fatal("legacy sandtable report without presentation did not retain its replay")
		}
		if original := runDeliverySandtable(t, relogged, read).Report; !reflect.DeepEqual(original, report) {
			t.Fatal("creating an isolated legacy fixture changed the source report")
		}
		if filename := os.Getenv("SANGUO_TEST_SAND_REPORT_EXPORT"); filename != "" {
			raw, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filename, raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("sandtable.command report %d retained %d initial units and %d events after relogin; legacy %d retained replay and outsider was rejected",
			report.ID, len(report.Presentation.InitialUnits), len(report.Replay.Events), legacy.ID)
	}, nil)
}

func verifyDeliverySandtableInitialUnits(t *testing.T, report *sandtable.Report) {
	t.Helper()
	if report == nil || report.Presentation == nil || report.Presentation.SceneType != "sandtable" ||
		report.Presentation.ConfigVersion == "" || len(report.Replay.Events) == 0 {
		t.Fatalf("authority did not publish a sandtable formation: %+v", report)
	}
	finalSides := make(map[string]int, len(report.Replay.FinalUnits))
	for _, unit := range report.Replay.FinalUnits {
		finalSides[unit.UnitID] = unit.Side
	}
	initialIDs := make(map[string]bool, len(report.Presentation.InitialUnits))
	var count [2]int
	for _, unit := range report.Presentation.InitialUnits {
		side, exists := finalSides[unit.UnitID]
		if !exists || side < 0 || side > 1 || side != unit.Side || initialIDs[unit.UnitID] ||
			unit.GeneralID <= 0 || unit.Name == "" || unit.Troop == "" ||
			unit.Row < 0 || unit.Row >= 3 || unit.Col < 0 || unit.Col >= 4 {
			t.Fatalf("sandtable formation did not retain an authoritative start slot: %+v", unit)
		}
		count[side]++
		initialIDs[unit.UnitID] = true
	}
	if count[0] == 0 || count[1] == 0 {
		t.Fatalf("sandtable formation should include both sides: %v", count)
	}
	for _, event := range report.Replay.Events {
		if event.Tick == 0 && event.Type == "charge" && !initialIDs[event.ActorID] {
			t.Fatalf("sandbox unit %s started without an authoritative position", event.ActorID)
		}
	}
}
