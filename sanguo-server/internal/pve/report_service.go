package pve

import (
	"context"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/model"
)

type ReportSettings struct {
	RetentionDays int `json:"report_retention_days"`
	Limit         int `json:"recent_reports_per_player"`
}

func LoadReportSettings(dir string) (ReportSettings, error) {
	var home struct {
		Settings ReportSettings `json:"settings"`
	}
	if err := readRoutineJSON(dir, "account_home", &home); err != nil {
		return ReportSettings{}, err
	}
	settings := home.Settings
	if settings.RetentionDays <= 0 || int64(settings.RetentionDays) > math.MaxInt64/int64(24*time.Hour) || settings.Limit <= 0 {
		return ReportSettings{}, fmt.Errorf("invalid PVE report retention settings")
	}
	return settings, nil
}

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

func (s *Service) WithReports(repo reportRepository, window ReportSettings) *Service {
	s.reports, s.window = repo, window
	return s
}

func (s *Service) Reports(ctx context.Context, role model.Role) (BattleReportList, error) {
	if role.OriginServerID <= 0 || role.RoleID <= 0 || role.ServerID <= 0 {
		return BattleReportList{}, ErrInvalid
	}
	if s.reports == nil {
		return BattleReportList{}, ErrLocked
	}
	summaries, err := s.reports.RecentReports(ctx, role, s.reportCutoff(), s.window.Limit)
	return BattleReportList{Reports: summaries}, err
}

func (s *Service) Report(ctx context.Context, role model.Role, reportID int64) (Result, error) {
	if role.OriginServerID <= 0 || role.RoleID <= 0 || role.ServerID <= 0 || reportID <= 0 {
		return Result{}, ErrInvalid
	}
	if s.reports == nil {
		return Result{}, ErrLocked
	}
	return s.reports.RecentReport(ctx, role, reportID, s.reportCutoff(), s.window.Limit)
}

func (s *Service) reportCutoff() time.Time {
	return s.now().UTC().Add(-time.Duration(s.window.RetentionDays) * 24 * time.Hour)
}
