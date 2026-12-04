package pve

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

const recentReportWindow = `
	FROM pve_receipts
	WHERE origin_server_id=? AND role_id=? AND has_replay=1 AND created_at>=?
	ORDER BY created_at DESC, id DESC
	LIMIT ?`

func (r *MySQLRepo) RecentReports(ctx context.Context, role model.Role, cutoff time.Time, limit int) ([]BattleReportSummary, error) {
	const query = "SELECT id, mode, created_at, replay_winner_side" + recentReportWindow
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reports := make([]BattleReportSummary, 0, limit)
	for rows.Next() {
		var summary BattleReportSummary
		if err := rows.Scan(&summary.ID, &summary.Mode, &summary.PlayedAt, &summary.WinnerSide); err != nil {
			return nil, err
		}
		summary.PlayedAt = summary.PlayedAt.UTC()
		reports = append(reports, summary)
	}
	return reports, rows.Err()
}

func (r *MySQLRepo) RecentReport(ctx context.Context, role model.Role, reportID int64, cutoff time.Time, limit int) (Result, error) {
	const query = `SELECT p.result_json FROM pve_receipts p
		JOIN (SELECT id` + recentReportWindow + `) recent ON p.id=recent.id
		WHERE recent.id=?`
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit, reportID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}
	var result Result
	if err := json.Unmarshal(raw, &result); err != nil {
		return Result{}, err
	}
	return result, nil
}
