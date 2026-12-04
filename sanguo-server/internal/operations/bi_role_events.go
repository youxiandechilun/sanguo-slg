package operations

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type RoleAnalytics struct {
	db *sql.DB
}

func NewRoleAnalytics(db *sql.DB) *RoleAnalytics { return &RoleAnalytics{db: db} }

func (a *RoleAnalytics) RecordTutorialStep(ctx context.Context, role model.Role, completed, started string, at time.Time) error {
	query := dbtx.Queryer(ctx, a.db)
	if completed != "" {
		// Only observed starts qualify for durations. Historic completion flags are never used as start times.
		const finish = `UPDATE game_bi_ftue_steps SET completed_at=GREATEST(?,started_at),completed_server_id=?
		 WHERE origin_server_id=? AND role_id=? AND step_id=? AND completed_at IS NULL`
		if _, err := query.ExecContext(ctx, finish, at.UTC(), role.ServerID, role.OriginServerID, role.RoleID, completed); err != nil {
			return fmt.Errorf("finish tutorial BI fact: %w", err)
		}
	}
	if started != "" {
		const start = `INSERT INTO game_bi_ftue_steps(origin_server_id,role_id,step_id,started_at) VALUES(?,?,?,?)
		 ON DUPLICATE KEY UPDATE started_at=game_bi_ftue_steps.started_at`
		if _, err := query.ExecContext(ctx, start, role.OriginServerID, role.RoleID, started, at.UTC()); err != nil {
			return fmt.Errorf("start tutorial BI fact: %w", err)
		}
	}
	return nil
}

func (a *RoleAnalytics) RecordGameAnalytics(ctx context.Context, role model.Role, eventID string, at time.Time, facts model.RoleAnalytics) error {
	if facts.AccountLevel > 0 {
		if err := a.store(ctx, role, "account_level_up", eventID, at, facts.AccountLevel); err != nil {
			return err
		}
	}
	if facts.OccupiedCity == 0 {
		return nil
	}
	// A domain command holds the attacking role lock here. Its successful receipt is stored after this call.
	// Older occupations have committed receipts even if they predate BI collection.
	const previous = `SELECT EXISTS(SELECT 1 FROM sheji_receipts WHERE origin_server_id=? AND role_id=?
	 AND JSON_UNQUOTE(JSON_EXTRACT(result_json,'$.outcome'))='win')`
	var occupiedBefore bool
	if err := dbtx.Queryer(ctx, a.db).QueryRowContext(ctx, previous, role.OriginServerID, role.RoleID).Scan(&occupiedBefore); err != nil {
		return fmt.Errorf("check earlier city occupation: %w", err)
	}
	if occupiedBefore {
		return nil
	}
	return a.store(ctx, role, "first_sheji_occupy", "", at, facts.OccupiedCity)
}

func (a *RoleAnalytics) store(ctx context.Context, role model.Role, kind, key string, at time.Time, value int) error {
	const insert = `INSERT INTO game_bi_role_events (origin_server_id,role_id,event_kind,event_key,logical_server_id,occurred_at,fact_value)
	 VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE occurred_at=game_bi_role_events.occurred_at`
	_, err := dbtx.Queryer(ctx, a.db).ExecContext(ctx, insert, role.OriginServerID, role.RoleID, kind, key, role.ServerID, at.UTC(), value)
	if err != nil {
		return fmt.Errorf("write %s BI fact: %w", kind, err)
	}
	return nil
}

func (a *RoleAnalytics) RecordRechargeRank(ctx context.Context, role model.Role, source string, at time.Time, fact model.RechargeRankFact) error {
	const insert = `INSERT INTO game_bi_recharge_rank_changes (logical_server_id,source_key,position,origin_server_id,role_id,board,period_key,total_jade,occurred_at)
	 VALUES(?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE occurred_at=game_bi_recharge_rank_changes.occurred_at`
	_, err := dbtx.Queryer(ctx, a.db).ExecContext(ctx, insert, role.ServerID, source, fact.Position, role.OriginServerID, role.RoleID,
		fact.Board, fact.Period, fact.TotalJade, at.UTC())
	if err != nil {
		return fmt.Errorf("write recharge rank change: %w", err)
	}
	return nil
}
