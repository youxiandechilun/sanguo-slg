package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/arena"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
	"sanguo-server/internal/sheji"
)

type deliveryConflictReport struct {
	ID         int64     `json:"report_id,string"`
	Mode       string    `json:"mode"`
	PlayedAt   time.Time `json:"played_at"`
	WinnerSide int       `json:"winner_side"`
}

type deliveryStoredReport struct {
	ID          int64
	Fingerprint []byte
	Payload     string
}

func TestRealArenaAndShejiReportHistory(t *testing.T) {
	schema, baseURL := "sanguo_delivery_batch6_reports_test", "http://127.0.0.1:18087"
	switch os.Getenv("SANGUO_TEST_REPORT_GAME_URL") {
	case "http://127.0.0.1:18088":
		schema, baseURL = "sanguo_delivery_batch6_rehearsal_test", "http://127.0.0.1:18088"
	case "http://127.0.0.1:18091":
		schema, baseURL = "sanguo_delivery_batch6_arena_render_test", "http://127.0.0.1:18091"
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_REPORT_", baseURL, schema)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, login, card := createDeliveryRole(t, base, 1001, "repown")
	other, _, otherCard := createDeliveryRole(t, base, 1001, "repoth")
	for _, actor := range []struct {
		c    deliveryRequestClient
		role model.Role
	}{{c, card.Role}, {other, otherCard.Role}} {
		seedDeliveryDailyRole(t, db, actor.role, 190, 0, []int{6101, 6201, 6301, 6401, 6102, 6202})
		saveDeliveryFormation(t, actor.c, "history-pve-setup", 6, 6401)
		version := copyDeliveryConflictFormation(t, actor.c, formation.Arena, 6, "history-arena-setup")
		actor.c.post("formation.defense.publish", formation.PublishRequest{RequestID: "history-arena-defense", Version: version}).
			decode(t, http.StatusOK, 0, nil)
	}
	enter := arena.Command{Action: "enter", RequestID: "history-arena-enter"}
	doDeliveryHistoryArenaCommand(t, other, enter)
	doDeliveryHistoryArenaCommand(t, c, enter)
	practice := arena.Command{Action: "practice", RequestID: "history-arena-legacy-practice"}
	duel := arena.Command{Action: "challenge", Target: otherCard.Role.RoleID, RequestID: "history-arena-ranked"}
	sparring := doDeliveryHistoryArenaCommand(t, c, practice)
	matched := doDeliveryHistoryArenaCommand(t, c, duel)
	if sparring.Replay == nil || !sparring.Practice || matched.Replay == nil || matched.Practice || matched.Stale {
		t.Fatal("expected a real unranked duel and a committed ranked challenge")
	}
	verifyDeliveryArenaPresentation(t, sparring)
	verifyDeliveryArenaPresentation(t, matched)
	copyDeliveryConflictFormation(t, c, formation.Sheji, 6, "history-sheji-setup")
	var cities sheji.Result
	c.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &cities)
	i := slices.IndexFunc(cities.Cities, func(city sheji.CityView) bool { return city.Tier == "normal" && city.Owner == nil })
	if i < 0 {
		t.Fatal("no neutral default city in the isolated realm")
	}
	target := cities.Cities[i]
	conquest := sheji.Command{Action: "challenge", City: target.ID, Version: &target.Version, RequestID: "history-sheji-legacy"}
	var battle sheji.Result
	c.post("sheji.command", conquest).decode(t, http.StatusOK, 0, &battle)
	if battle.Outcome != "win" || battle.Replay == nil || battle.City == nil {
		t.Fatal("expected a real committed neutral conquest")
	}
	var claim sheji.Result
	c.post("sheji.command", sheji.Command{Action: "claim", City: target.ID, Version: &battle.City.Version, RequestID: "history-sheji-nonbattle"}).
		decode(t, http.StatusOK, 0, &claim)
	if claim.Replay != nil {
		t.Fatal("city income claim unexpectedly stored a battle")
	}

	practiceRow := readDeliveryStoredReport(t, db, "arena_receipts", card.Role, practice.RequestID)
	rankRow := readDeliveryStoredReport(t, db, "arena_receipts", card.Role, duel.RequestID)
	cityRow := readDeliveryStoredReport(t, db, "sheji_receipts", card.Role, conquest.RequestID)
	var migrated int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=?
		AND table_name IN ('arena_receipts','sheji_receipts') AND column_name='played_at'`, schema).Scan(&migrated)
	if err != nil {
		t.Fatal(err)
	}
	if migrated == 0 {
		unproven := arena.Command{Action: "practice", RequestID: "history-arena-no-proven-time"}
		insertDeliveryLegacyConflictFixture(t, db, card.Role, "arena_receipts", 17, unproven.RequestID, unproven, practiceRow.Payload)
		insertDeliveryLegacyConflictFixture(t, db, card.Role, "sheji_receipts", 17, "history-sheji-no-proven-time", conquest, cityRow.Payload)
		applyDeliveryConflictHistoryMigration(t, ctx, db, schema)
		for _, check := range []struct {
			table string
			row   deliveryStoredReport
		}{{"arena_receipts", practiceRow}, {"arena_receipts", rankRow}, {"sheji_receipts", cityRow}} {
			var stamp time.Time
			err := db.QueryRow("SELECT played_at FROM "+check.table+" WHERE id=?", check.row.ID).Scan(&stamp)
			want := time.UnixMilli(1735689600000 + (check.row.ID >> 22)).UTC()
			if err != nil || !stamp.Equal(want) {
				t.Fatalf("%s legacy Snowflake time: got=%s want=%s: %v", check.table, stamp, want, err)
			}
		}
		unrecovered := doDeliveryHistoryArenaCommand(t, c, unproven)
		if !reflect.DeepEqual(unrecovered, sparring) {
			t.Fatal("uncertain-date arena command lost its legacy recovery")
		}
		var unrecoveredCity sheji.Result
		c.post("sheji.command", sheji.Command{Action: "receipt", RequestID: "history-sheji-no-proven-time"}).
			decode(t, http.StatusOK, 0, &unrecoveredCity)
		if !reflect.DeepEqual(unrecoveredCity, battle) {
			t.Fatal("uncertain-date sheji command lost its legacy recovery")
		}
		for _, table := range []string{"arena_receipts", "sheji_receipts"} {
			var stamp sql.NullTime
			err := db.QueryRow("SELECT played_at FROM " + table + " WHERE id=17").Scan(&stamp)
			if err != nil || stamp.Valid {
				t.Fatalf("%s invented an old timestamp: got=%+v error=%v", table, stamp, err)
			}
		}
		t.Log("0012 applied to authentic pre-migration ranked/practice/Sheji receipts; trusted Snowflake timestamps retained, uncertain timestamps stayed NULL and request recovery still worked")
	} else if migrated != 2 {
		t.Fatal("report fixture schema only partially migrated")
	}
	compareDeliveryStoredReport(t, db, "arena_receipts", card.Role, practice.RequestID, practiceRow)
	compareDeliveryStoredReport(t, db, "arena_receipts", card.Role, duel.RequestID, rankRow)
	compareDeliveryStoredReport(t, db, "sheji_receipts", card.Role, conquest.RequestID, cityRow)
	if retried := doDeliveryHistoryArenaCommand(t, c, duel); !reflect.DeepEqual(retried, matched) {
		t.Fatal("ranked arena replay by the original request changed")
	}
	var retriedCity sheji.Result
	c.post("sheji.command", conquest).decode(t, http.StatusOK, 0, &retriedCity)
	if !reflect.DeepEqual(retriedCity, battle) {
		t.Fatal("Sheji replay by the original request changed")
	}
	oldPractice := readDeliveryConflictReports(t, c, "arena")
	oldCity := readDeliveryConflictReports(t, c, "sheji")
	if len(oldPractice) != 2 || oldPractice[0].ID != rankRow.ID || oldPractice[0].Mode != "arena" ||
		oldPractice[1].ID != practiceRow.ID || oldPractice[1].Mode != "arena_practice" ||
		len(oldCity) != 1 || oldCity[0].ID != cityRow.ID || oldCity[0].Mode != "sheji" {
		t.Fatalf("authentic legacy summary mismatch: arena=%+v sheji=%+v", oldPractice, oldCity)
	}
	t.Logf("original payload and settlement data preserved; arena ranked=%d, practice=%d, sheji=%d, enter/claim and unknown-date excluded",
		rankRow.ID, practiceRow.ID, cityRow.ID)

	newPractice := arena.Command{Action: "practice", RequestID: "history-arena-after-migration"}
	doDeliveryHistoryArenaCommand(t, c, newPractice)
	newRow := readDeliveryStoredReport(t, db, "arena_receipts", card.Role, newPractice.RequestID)
	if first := readDeliveryConflictReports(t, c, "arena")[0]; first.ID != newRow.ID || first.PlayedAt.Before(time.Now().Add(-30*time.Second)) {
		t.Fatalf("new receipt did not receive a database timestamp and top position: %+v", first)
	}
	c = reloginTutorialRole(t, c, login, card)
	for _, row := range []struct {
		table string
		id    int64
	}{{"arena_receipts", rankRow.ID}, {"sheji_receipts", cityRow.ID}} {
		result, err := db.Exec("UPDATE "+row.table+" SET server_id=902 WHERE id=? AND server_id=1001 AND origin_server_id=? AND role_id=?",
			row.id, card.Role.OriginServerID, card.Role.RoleID)
		checkFixtureRows(t, result, err, 1)
	}
	var arenaDetail arena.Result
	c.post("arena.report", encodeDeliveryReportID(rankRow.ID)).decode(t, http.StatusOK, 0, &arenaDetail)
	if !reflect.DeepEqual(arenaDetail, matched) {
		t.Fatal("arena detail did not return the original battle result")
	}
	var shejiDetail sheji.Result
	c.post("sheji.report", encodeDeliveryReportID(cityRow.ID)).decode(t, http.StatusOK, 0, &shejiDetail)
	if !reflect.DeepEqual(shejiDetail, battle) {
		t.Fatal("Sheji detail did not return the original battle result")
	}
	other.post("arena.report", encodeDeliveryReportID(rankRow.ID)).decode(t, http.StatusNotFound, 40461, nil)
	other.post("sheji.report", encodeDeliveryReportID(cityRow.ID)).decode(t, http.StatusNotFound, 47007, nil)
	c.post("arena.report", encodeDeliveryReportID(0)).decode(t, http.StatusBadRequest, 40061, nil)
	c.post("sheji.report", encodeDeliveryReportID(0)).decode(t, http.StatusBadRequest, 47002, nil)
	checkDeliveryConflictReportBounds(t, db, c, card.Role, "arena", sparring, time.Now().UTC(), 40461)
	checkDeliveryConflictReportBounds(t, db, c, card.Role, "sheji", battle, time.Now().UTC(), 47007)
	if targetPath := os.Getenv("SANGUO_TEST_REPORT_EXPORT_LOGIN"); targetPath == "1" && baseURL == "http://127.0.0.1:18088" {
		exportDeliveryWindowsRole(t, "unity-18088-battle-reports.json", c, login, card, map[string]any{
			"arena_ranked_report_id":   strconv.FormatInt(rankRow.ID, 10),
			"arena_practice_report_id": strconv.FormatInt(newRow.ID, 10),
			"sheji_report_id":          strconv.FormatInt(cityRow.ID, 10),
		})
	}
	if targetPath := os.Getenv("SANGUO_TEST_REPORT_EXPORT_RENDER_RECEIPT"); targetPath != "" {
		exportDeliveryArenaRenderReceipt(t, targetPath, rankRow.ID, arenaDetail)
	}
	t.Log("both live domains restore original replay after relogin and retain origin scope across a fixture receipt route change; outsider and expired IDs rejected, 50-report scope applies to list and detail")
}

func exportDeliveryArenaRenderReceipt(t *testing.T, targetPath string, id int64, result arena.Result) {
	t.Helper()
	raw, err := json.MarshalIndent(struct {
		Replay       *battle.BattleReplay `json:"replay"`
		Presentation *battle.Presentation `json:"presentation"`
	}{Replay: result.Replay, Presentation: result.Presentation}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("exported owner-authorized arena report %d from arena.report: %d initial units, %d events", id,
		len(result.Presentation.InitialUnits), len(result.Replay.Events))
}

func verifyDeliveryArenaPresentation(t *testing.T, result arena.Result) {
	t.Helper()
	presentation := result.Presentation
	if presentation == nil || presentation.SceneType != "arena" || presentation.ConfigVersion == "" ||
		len(presentation.InitialUnits) != 12 {
		t.Fatalf("wrong presentation for a six-versus-six arena result: %+v", presentation)
	}
	finalSides := make(map[string]int, len(result.Replay.FinalUnits))
	for _, unit := range result.Replay.FinalUnits {
		finalSides[unit.UnitID] = unit.Side
	}
	var counts [2]int
	positions := make(map[[3]int]bool, 12)
	seen := make(map[string]bool, 12)
	for _, unit := range presentation.InitialUnits {
		side, exists := finalSides[unit.UnitID]
		position := [3]int{unit.Side, unit.Row, unit.Col}
		if !exists || side != unit.Side || side < 0 || side > 1 ||
			unit.Name == "" || unit.GeneralID <= 0 || unit.Troop == "" ||
			unit.Row < 0 || unit.Row >= 3 || unit.Col < 0 || unit.Col >= 4 ||
			positions[position] || seen[unit.UnitID] {
			t.Fatalf("arena initial formation diverges from battle units: %+v", unit)
		}
		counts[side]++
		seen[unit.UnitID] = true
		positions[position] = true
	}
	if counts != [2]int{6, 6} {
		t.Fatalf("arena initial formation sides: %v", counts)
	}
}

func doDeliveryHistoryArenaCommand(t *testing.T, c deliveryRequestClient, command arena.Command) arena.Result {
	t.Helper()
	body := struct {
		RequestID string `json:"request_id"`
		Target    int64  `json:"target_role_id,string,omitempty"`
	}{command.RequestID, command.Target}
	var result arena.Result
	c.post("arena."+command.Action, body).decode(t, http.StatusOK, 0, &result)
	return result
}

func encodeDeliveryReportID(id int64) map[string]string {
	return map[string]string{"report_id": strconv.FormatInt(id, 10)}
}

func readDeliveryStoredReport(t *testing.T, db *sql.DB, table string, role model.Role, key string) deliveryStoredReport {
	t.Helper()
	var row deliveryStoredReport
	err := db.QueryRow("SELECT id,fingerprint,result_json FROM "+table+" WHERE origin_server_id=? AND role_id=? AND request_id=?",
		role.OriginServerID, role.RoleID, key).Scan(&row.ID, &row.Fingerprint, &row.Payload)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func compareDeliveryStoredReport(t *testing.T, db *sql.DB, table string, role model.Role, key string, expected deliveryStoredReport) {
	t.Helper()
	if row := readDeliveryStoredReport(t, db, table, role, key); !reflect.DeepEqual(row, expected) {
		t.Fatalf("migration changed the original %s payload or request hash for %s", table, key)
	}
}

func insertDeliveryLegacyConflictFixture(t *testing.T, db *sql.DB, role model.Role, table string, id int64, key string, command any, payload string) {
	t.Helper()
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(encoded)
	_, err = db.Exec("INSERT INTO "+table+" (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json) VALUES(?,?,?,?,?,?,?)",
		id, role.ServerID, role.OriginServerID, role.RoleID, key, hash[:], payload)
	if err != nil {
		t.Fatal(err)
	}
}

func applyDeliveryConflictHistoryMigration(t *testing.T, ctx context.Context, db *sql.DB, schema string) {
	t.Helper()
	path := filepath.Join("..", "..", "sql", "migrations", "0012_arena_sheji_recent_reports.sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dedicated := schema == "sanguo_delivery_batch6_reports_test" || schema == "sanguo_delivery_batch6_rehearsal_test"
	if !dedicated || !strings.Contains(string(raw), "USE sanguo_slg;") {
		t.Fatal("migration must be explicitly scoped to the isolated report schema")
	}
	migration := strings.Replace(string(raw), "USE sanguo_slg;", "USE "+schema+";", 1)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, command := range strings.Split(migration, ";") {
		command = strings.TrimSpace(command)
		if command != "" {
			if _, err := conn.ExecContext(ctx, command); err != nil {
				t.Fatalf("0012 migration statement failed: %v\n%s", err, command)
			}
		}
	}
}

func readDeliveryConflictReports(t *testing.T, c deliveryRequestClient, domain string) []deliveryConflictReport {
	t.Helper()
	var list struct {
		Reports []deliveryConflictReport `json:"reports"`
	}
	c.post(domain+".reports", struct{}{}).decode(t, http.StatusOK, 0, &list)
	return list.Reports
}

func checkDeliveryConflictReportBounds(t *testing.T, db *sql.DB, c deliveryRequestClient, role model.Role,
	domain string, replay any, now time.Time, missing int) {
	t.Helper()
	const reportsAdded = 52
	table := domain + "_receipts"
	_, ids := openDeliverySpecialAssets(t, db)
	add := func(key string, payload any, played time.Time) int64 {
		t.Helper()
		id, err := ids.Next()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		fingerprint := sha256.Sum256([]byte(key))
		_, err = db.Exec("INSERT INTO "+table+" (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json,played_at) VALUES (?,?,?,?,?,?,?,?)",
			id, role.ServerID, role.OriginServerID, role.RoleID, key, fingerprint[:], string(raw), played)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	retired := add("history-fixture-older-than-seven", replay, now.Add(-8*24*time.Hour))
	var oldest int64
	for i := 0; i < reportsAdded; i++ {
		id := add(fmt.Sprintf("history-fixture-limit-%d", i), replay, now.Add(-time.Minute))
		if i == 0 {
			oldest = id
		}
	}
	var stale int64
	switch duplicate := replay.(type) {
	case arena.Result:
		legacy := duplicate
		legacy.Presentation = nil
		legacyID := add("history-fixture-legacy-without-presentation", legacy, now.Add(-time.Second))
		var restored arena.Result
		c.post(domain+".report", encodeDeliveryReportID(legacyID)).decode(t, http.StatusOK, 0, &restored)
		if !reflect.DeepEqual(restored, legacy) {
			t.Fatal("legacy arena report missing presentation did not keep its original replay")
		}
		duplicate.Stale = true
		stale = add("history-fixture-stale", duplicate, now)
	case sheji.Result:
		duplicate.Outcome = "stale"
		stale = add("history-fixture-stale", duplicate, now)
	default:
		t.Fatal("invalid conflict report fixture type")
	}
	c.post(domain+".report", encodeDeliveryReportID(retired)).decode(t, http.StatusNotFound, missing, nil)
	c.post(domain+".report", encodeDeliveryReportID(oldest)).decode(t, http.StatusNotFound, missing, nil)
	c.post(domain+".report", encodeDeliveryReportID(stale)).decode(t, http.StatusNotFound, missing, nil)
	reported := readDeliveryConflictReports(t, c, domain)
	if len(reported) != 50 || slices.ContainsFunc(reported, func(row deliveryConflictReport) bool {
		return row.ID == oldest || row.ID == retired || row.ID == stale
	}) {
		t.Fatalf("%s listed expired, older-than-cap, stale or incorrect count: len=%d", domain, len(reported))
	}
	for i := 1; i < len(reported); i++ {
		a, b := reported[i-1], reported[i]
		if a.PlayedAt.Before(b.PlayedAt) || a.PlayedAt.Equal(b.PlayedAt) && a.ID <= b.ID {
			t.Fatalf("%s report sequence not descending by time and ID: %+v → %+v", domain, a, b)
		}
	}
	checkDeliveryConflictReportIndex(t, db, role, domain, now)
}

func checkDeliveryConflictReportIndex(t *testing.T, db *sql.DB, role model.Role, domain string, now time.Time) {
	t.Helper()
	var plan []byte
	fields := "id,played_at,report_winner_side"
	if domain == "arena" {
		fields += ",report_is_practice"
	}
	query := "EXPLAIN FORMAT=JSON SELECT " + fields + " FROM " + domain + "_receipts" +
		" WHERE origin_server_id=? AND role_id=? AND has_report=1 AND played_at>=? ORDER BY played_at DESC,id DESC LIMIT 50"
	err := db.QueryRow(query, role.OriginServerID, role.RoleID, now.Add(-7*24*time.Hour)).Scan(&plan)
	text := string(plan)
	index := "idx_" + domain + "_recent_reports"
	if err != nil || !strings.Contains(text, `"key": "`+index+`"`) || !strings.Contains(text, `"using_index": true`) ||
		strings.Contains(text, `"using_filesort": true`) || strings.Contains(text, `"result_json"`) {
		t.Fatalf("%s recent report list did not use the covered index: %s (%v)", domain, text, err)
	}
	t.Logf("%s MySQL JSON EXPLAIN covering index=%s; direct summary projection, no result_json/filesort", domain, index)
}
