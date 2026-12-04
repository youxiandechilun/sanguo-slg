package arena

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type BattleReportSummary struct {
	ID         int64     `json:"report_id,string"`
	Mode       string    `json:"mode"`
	PlayedAt   time.Time `json:"played_at"`
	WinnerSide int       `json:"winner_side"`
}

type BattleReportList struct {
	Reports []BattleReportSummary `json:"reports"`
}

type reportRepository interface {
	RecentReports(context.Context, model.Role, time.Time, int) ([]BattleReportSummary, error)
	RecentReport(context.Context, model.Role, int64, time.Time, int) (Result, error)
}

func (s *Service) WithReportWindow(retention time.Duration, limit int) *Service {
	s.reportRetention, s.reportLimit = retention, limit
	return s
}

func (s *Service) Reports(ctx context.Context, role model.Role) (BattleReportList, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 {
		return BattleReportList{}, ErrInvalid
	}
	repo, ok := s.repo.(reportRepository)
	if !ok || s.reportRetention <= 0 || s.reportLimit <= 0 {
		return BattleReportList{}, ErrLocked
	}
	reports, err := repo.RecentReports(ctx, role, s.now().UTC().Add(-s.reportRetention), s.reportLimit)
	return BattleReportList{Reports: reports}, err
}

func (s *Service) Report(ctx context.Context, role model.Role, id int64) (Result, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 || id <= 0 {
		return Result{}, ErrInvalid
	}
	repo, ok := s.repo.(reportRepository)
	if !ok || s.reportRetention <= 0 || s.reportLimit <= 0 {
		return Result{}, ErrLocked
	}
	return repo.RecentReport(ctx, role, id, s.now().UTC().Add(-s.reportRetention), s.reportLimit)
}

const recentReportWindow = `
	FROM arena_receipts
	WHERE origin_server_id=? AND role_id=? AND has_report=1 AND played_at>=?
	ORDER BY played_at DESC,id DESC
	LIMIT ?`

func (r *MySQLRepo) RecentReports(ctx context.Context, role model.Role, cutoff time.Time, limit int) ([]BattleReportSummary, error) {
	const query = "SELECT id,played_at,report_winner_side,report_is_practice" + recentReportWindow
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reports := make([]BattleReportSummary, 0, limit)
	for rows.Next() {
		summary := BattleReportSummary{Mode: "arena"}
		var practice bool
		if err := rows.Scan(&summary.ID, &summary.PlayedAt, &summary.WinnerSide, &practice); err != nil {
			return nil, err
		}
		if practice {
			summary.Mode = "arena_practice"
		}
		summary.PlayedAt = summary.PlayedAt.UTC()
		reports = append(reports, summary)
	}
	return reports, rows.Err()
}

func (r *MySQLRepo) RecentReport(ctx context.Context, role model.Role, id int64, cutoff time.Time, limit int) (Result, error) {
	const query = `SELECT r.result_json FROM arena_receipts r
		JOIN (SELECT id` + recentReportWindow + `) recent ON r.id=recent.id WHERE recent.id=?`
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit, id).Scan(&raw)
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
