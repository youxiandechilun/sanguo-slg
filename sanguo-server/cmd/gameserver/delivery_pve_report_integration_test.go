package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

type deliveryReportQuery struct {
	ReportID int64 `json:"report_id,string"`
}

func TestRealPVEReportCenter(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryProfileDatabase(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	client, login, role := createDeliveryRole(t, base, 1001, "pverpt")
	otherClient, _, other := createDeliveryRole(t, base, 1001, "rptage")
	t.Logf("isolated PVE report roles: limit=%d age=%d", role.RoleID, other.RoleID)
	base.post("pve.reports", struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "report-trial-skip"}).decode(t, http.StatusOK, 0, nil)
	client.post("recruit.draw", recruit.DrawRequest{
		RequestID: "report-tutorial-first", HallID: recruit.NormalHall, DrawCount: 1,
		PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle,
	}).decode(t, http.StatusOK, 0, nil)
	saveTutorialFormation(t, client, "report-formation", 1)
	const fightID = "report-campaign-first"
	var original pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 1, RequestID: fightID}).decode(t, http.StatusOK, 0, &original)
	if original.Replay == nil || original.Presentation == nil {
		t.Fatal("current PVE battle did not persist a replay with optional presentation")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ids, err := snowflake.New(1018, clock.Now, snowflake.NewMySQLRepo(db, role.ServerID).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	legacy := original
	legacy.Presentation = nil
	now := time.Now().UTC().Truncate(time.Microsecond)
	tied := now.Add(-time.Hour)
	created := make([]int64, 0, 51)
	for i := range 51 {
		id := insertDeliveryReport(t, db, ctx, ids, role.Role, fmt.Sprintf("report-list-%02d", i), tied, legacy)
		created = append(created, id)
	}
	recentEdge := insertDeliveryReport(t, db, ctx, ids, other.Role, "report-age-recent", now.Add(-7*24*time.Hour+time.Minute), legacy)
	olderEdge := insertDeliveryReport(t, db, ctx, ids, other.Role, "report-age-old", now.Add(-7*24*time.Hour-time.Minute), legacy)

	client = reloginTutorialRole(t, client, login, role)
	var reports pve.BattleReportList
	client.post("pve.reports", struct{}{}).decode(t, http.StatusOK, 0, &reports)
	if len(reports.Reports) != 50 || !reports.Reports[0].PlayedAt.After(tied) {
		t.Fatalf("recent reports length=%d or live battle not first", len(reports.Reports))
	}
	for i, report := range reports.Reports[1:] {
		want := created[len(created)-1-i]
		if report.ID != want || !report.PlayedAt.Equal(tied) || report.Mode != "campaign" || report.WinnerSide != original.Replay.WinnerSide {
			t.Fatalf("tie order or summary mismatch at %d: %+v want id=%d", i, report, want)
		}
	}
	if reports.Reports[0].Mode != "campaign" || reports.Reports[0].WinnerSide != original.Replay.WinnerSide {
		t.Fatalf("live report metadata=%+v", reports.Reports[0])
	}
	var live, historical, receipt pve.Result
	client.post("pve.report", deliveryReportQuery{ReportID: reports.Reports[0].ID}).decode(t, http.StatusOK, 0, &live)
	client.post("pve.report", deliveryReportQuery{ReportID: created[50]}).decode(t, http.StatusOK, 0, &historical)
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "receipt", Reference: fightID}).decode(t, http.StatusOK, 0, &receipt)
	if !reflect.DeepEqual(live, original) || !reflect.DeepEqual(receipt, original) || !reflect.DeepEqual(historical, legacy) {
		t.Fatal("report read changed a live receipt or historical presentation compatibility")
	}
	client.post("pve.report", deliveryReportQuery{ReportID: created[0]}).decode(t, http.StatusNotFound, 43004, nil)
	client.post("pve.report", deliveryReportQuery{ReportID: recentEdge}).decode(t, http.StatusNotFound, 43004, nil)
	otherClient.post("pve.report", deliveryReportQuery{ReportID: reports.Reports[0].ID}).decode(t, http.StatusNotFound, 43004, nil)
	var edge pve.BattleReportList
	otherClient.post("pve.reports", struct{}{}).decode(t, http.StatusOK, 0, &edge)
	if len(edge.Reports) != 1 || edge.Reports[0].ID != recentEdge {
		t.Fatalf("report seven-day boundary=%+v", edge.Reports)
	}
	otherClient.post("pve.report", deliveryReportQuery{ReportID: olderEdge}).decode(t, http.StatusNotFound, 43004, nil)
	receipt = pve.Result{}
	otherClient.post("pve.command", pve.Command{Mode: "campaign", Action: "receipt", Reference: "report-age-old"}).
		decode(t, http.StatusOK, 0, &receipt)
	if !reflect.DeepEqual(receipt, legacy) {
		t.Fatal("aged report removed the old command recovery result")
	}
	checkDeliveryReportExplain(t, db, ctx, role.Role, now)
	t.Log("PVE report fixture: 50 latest by played time and descending ID, seven-day boundary, cross-character denial, complete single replay, legacy receipt recovery")
}

func insertDeliveryReport(t *testing.T, db *sql.DB, ctx context.Context, ids *snowflake.Generator,
	role model.Role, requestID string, played time.Time, result pve.Result) int64 {
	t.Helper()
	id, err := ids.Next()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256([]byte(requestID))
	_, err = db.ExecContext(ctx, `INSERT INTO pve_receipts
		(id,server_id,origin_server_id,role_id,mode,request_id,fingerprint,result_json,created_at)
		VALUES (?,?,?,?,'campaign',?,?,?,?)`,
		id, role.ServerID, role.OriginServerID, role.RoleID, requestID, fingerprint[:], string(payload), played)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func checkDeliveryReportExplain(t *testing.T, db *sql.DB, ctx context.Context, role model.Role, now time.Time) {
	t.Helper()
	const query = `EXPLAIN FORMAT=JSON SELECT id, mode, created_at, replay_winner_side FROM pve_receipts
		WHERE origin_server_id=? AND role_id=? AND has_replay=1 AND created_at>=?
		ORDER BY created_at DESC, id DESC LIMIT ?`
	var raw []byte
	if err := db.QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, now.Add(-7*24*time.Hour), 50).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	type explainTable struct {
		Key          string   `json:"key"`
		UsingIndex   bool     `json:"using_index"`
		RowsExamined int      `json:"rows_examined_per_scan"`
		UsedColumns  []string `json:"used_columns"`
	}
	var explain struct {
		QueryBlock struct {
			Table explainTable `json:"table"`
			Order *struct {
				Filesort bool         `json:"using_filesort"`
				Table    explainTable `json:"table"`
			} `json:"ordering_operation"`
		} `json:"query_block"`
	}
	if err := json.Unmarshal(raw, &explain); err != nil {
		t.Fatal(err)
	}
	table := explain.QueryBlock.Table
	if order := explain.QueryBlock.Order; order != nil {
		if order.Filesort {
			t.Fatalf("summary query used a filesort: %s", raw)
		}
		table = order.Table
	}
	if table.Key != "idx_pve_recent_reports" || !table.UsingIndex || slices.Contains(table.UsedColumns, "result_json") {
		t.Fatalf("summary query is not index-covered: %s", raw)
	}
	t.Logf("MySQL EXPLAIN: key=%s using_index=%t estimated_rows_examined=%d", table.Key, table.UsingIndex, table.RowsExamined)
	t.Logf("MySQL raw EXPLAIN: %s", raw)
}
