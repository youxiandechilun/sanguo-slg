package pve

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type DemonMySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewDemonMySQLRepo(db *sql.DB, ids IDGenerator) *DemonMySQLRepo {
	return &DemonMySQLRepo{db: db, ids: ids}
}

func (r *DemonMySQLRepo) Score(ctx context.Context, role model.Role, day int, damage int64, at time.Time) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		executor := dbtx.Queryer(tx, r.db)
		sealed, err := r.lockPeriod(tx, role.ServerID, day)
		if errors.Is(err, sql.ErrNoRows) {
			id, idErr := r.ids.Next()
			if idErr != nil {
				return idErr
			}
			const insert = `INSERT INTO pve_demon_periods (id,server_id,day_key) VALUES (?,?,?) ON DUPLICATE KEY UPDATE day_key=day_key`
			if _, idErr = executor.ExecContext(tx, insert, id, role.ServerID, day); idErr != nil {
				return fmt.Errorf("create demon day: %w", idErr)
			}
			sealed, err = r.lockPeriod(tx, role.ServerID, day)
		}
		if err != nil {
			return fmt.Errorf("lock demon day: %w", err)
		}
		if sealed {
			return nil
		}
		id, err := r.ids.Next()
		if err != nil {
			return err
		}
		const update = `INSERT INTO pve_demon_scores (id,server_id,day_key,origin_server_id,role_id,damage,reached_at)
		VALUES (?,?,?,?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE
		reached_at=CASE WHEN incoming.damage>pve_demon_scores.damage THEN incoming.reached_at ELSE pve_demon_scores.reached_at END,
		damage=GREATEST(pve_demon_scores.damage,incoming.damage)`
		_, err = executor.ExecContext(tx, update, id, role.ServerID, day, role.OriginServerID, role.RoleID, damage, at.UTC())
		if err != nil {
			return fmt.Errorf("record demon score: %w", err)
		}
		return nil
	})
}

func (r *DemonMySQLRepo) lockPeriod(ctx context.Context, server int64, day int) (bool, error) {
	var sealed bool
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT sealed FROM pve_demon_periods WHERE server_id=? AND day_key=? FOR UPDATE`, server, day).Scan(&sealed)
	return sealed, err
}

func (r *DemonMySQLRepo) Rankings(ctx context.Context, server int64, day, limit int) ([]DemonRank, error) {
	const query = `SELECT id,origin_server_id,role_id,COALESCE(settlement_rank,0),damage,reached_at
	FROM pve_demon_scores WHERE server_id=? AND day_key=? ORDER BY damage DESC,reached_at,role_id LIMIT ?`
	return r.list(ctx, query, server, day, limit)
}

func (r *DemonMySQLRepo) Unpaid(ctx context.Context, server int64, day, limit int) ([]DemonRank, error) {
	const query = `SELECT id,origin_server_id,role_id,settlement_rank,damage,reached_at
	FROM pve_demon_scores WHERE server_id=? AND day_key=? AND delivered=FALSE AND settlement_rank IS NOT NULL ORDER BY settlement_rank LIMIT ?`
	return r.list(ctx, query, server, day, limit)
}

func (r *DemonMySQLRepo) list(ctx context.Context, query string, server int64, day, limit int) ([]DemonRank, error) {
	if limit < 1 || limit > 128 {
		return nil, ErrInvalid
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, day, limit)
	if err != nil {
		return nil, fmt.Errorf("query demon ranks: %w", err)
	}
	defer rows.Close()
	result := make([]DemonRank, 0, limit)
	for rows.Next() {
		var row DemonRank
		row.Role.ServerID = server
		if err := rows.Scan(&row.ID, &row.Role.OriginServerID, &row.Role.RoleID, &row.Position, &row.Damage, &row.FirstReached); err != nil {
			return nil, fmt.Errorf("scan demon rank: %w", err)
		}
		row.PlayerID = row.Role.RoleID
		if row.Position == 0 {
			row.Position = len(result) + 1
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *DemonMySQLRepo) PendingDays(ctx context.Context, server int64, lastDay int) ([]int, error) {
	const query = `SELECT day_key FROM pve_demon_periods WHERE server_id=? AND completed=FALSE AND day_key<=? ORDER BY day_key LIMIT 32`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, lastDay)
	if err != nil {
		return nil, fmt.Errorf("query unsettled demon days: %w", err)
	}
	defer rows.Close()
	var dates []int
	for rows.Next() {
		var day int
		if err := rows.Scan(&day); err != nil {
			return nil, err
		}
		dates = append(dates, day)
	}
	return dates, rows.Err()
}

func (r *DemonMySQLRepo) Seal(ctx context.Context, server int64, day int) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		sealed, err := r.lockPeriod(tx, server, day)
		if err != nil {
			return fmt.Errorf("lock demon settlement day: %w", err)
		}
		if sealed {
			return nil
		}
		executor := dbtx.Queryer(tx, r.db)
		const assign = `UPDATE pve_demon_scores s JOIN (
		SELECT id,ROW_NUMBER() OVER (ORDER BY damage DESC,reached_at ASC,role_id ASC) AS position_number
		FROM pve_demon_scores WHERE server_id=? AND day_key=?
		) r ON r.id=s.id SET s.settlement_rank=r.position_number`
		if _, err := executor.ExecContext(tx, assign, server, day); err != nil {
			return fmt.Errorf("freeze demon ranks: %w", err)
		}
		_, err = executor.ExecContext(tx, `UPDATE pve_demon_periods SET sealed=TRUE WHERE server_id=? AND day_key=?`, server, day)
		return err
	})
}

func (r *DemonMySQLRepo) Deliver(ctx context.Context, row DemonRank, grant func(context.Context, model.Role, int) error) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		executor := dbtx.Queryer(tx, r.db)
		role := row.Role
		const lockRole = `SELECT server_id FROM players WHERE player_id=? AND origin_server_id=? FOR UPDATE`
		if err := executor.QueryRowContext(tx, lockRole, role.RoleID, role.OriginServerID).Scan(&role.ServerID); err != nil {
			return fmt.Errorf("route demon rank recipient: %w", err)
		}
		const lockScore = `SELECT delivered,settlement_rank FROM pve_demon_scores WHERE id=? AND origin_server_id=? AND role_id=? FOR UPDATE`
		var delivered bool
		var rank int
		if err := executor.QueryRowContext(tx, lockScore, row.ID, role.OriginServerID, role.RoleID).Scan(&delivered, &rank); err != nil {
			return fmt.Errorf("lock demon rank delivery: %w", err)
		}
		if delivered {
			return nil
		}
		if err := grant(tx, role, rank); err != nil {
			return err
		}
		_, err := executor.ExecContext(tx, `UPDATE pve_demon_scores SET delivered=TRUE WHERE id=?`, row.ID)
		return err
	})
}

func (r *DemonMySQLRepo) Complete(ctx context.Context, server int64, day int) error {
	const query = `UPDATE pve_demon_periods SET completed=TRUE WHERE server_id=? AND day_key=? AND sealed=TRUE
	AND NOT EXISTS (SELECT 1 FROM pve_demon_scores WHERE server_id=? AND day_key=? AND delivered=FALSE)`
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, server, day, server, day)
	if err != nil {
		return fmt.Errorf("complete demon settlement: %w", err)
	}
	return nil
}
