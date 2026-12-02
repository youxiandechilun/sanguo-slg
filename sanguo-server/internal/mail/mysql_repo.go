package mail

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct{ db *sql.DB }

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

func (r *MySQLRepo) UnreadCount(ctx context.Context, role model.Role, ranked bool) (int, error) {
	var count int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND ranked=? AND claimed_at IS NULL`, role.OriginServerID, role.RoleID, ranked).Scan(&count)
	return count, err
}

func (r *MySQLRepo) Enqueue(ctx context.Context, role model.Role, id int64, key string, hash [32]byte, subject string, grants []byte, at time.Time, ranked bool) error {
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		tx := dbtx.Queryer(ctx, r.db)
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_mail (id,server_id,origin_server_id,role_id,request_id,fingerprint,subject,grants_json,created_at,ranked)
			VALUES (?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, id, role.ServerID, role.OriginServerID, role.RoleID, key, hash[:], subject, grants, at, ranked); err != nil {
			return err
		}
		var previous []byte
		var wasRanked bool
		if err := tx.QueryRowContext(ctx, `SELECT fingerprint,ranked FROM game_mail WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&previous, &wasRanked); err != nil {
			return err
		}
		if !bytes.Equal(previous, hash[:]) {
			return ErrConflict
		}
		if ranked && !wasRanked {
			_, err := tx.ExecContext(ctx, `UPDATE game_mail SET ranked=TRUE WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key)
			return err
		}
		return nil
	})
}

func (r *MySQLRepo) Within(ctx context.Context, role model.Role, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		var id int64
		err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT player_id FROM players WHERE player_id=? AND origin_server_id=? AND server_id=? FOR UPDATE`, role.RoleID, role.OriginServerID, role.ServerID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return fn(ctx)
	})
}

func (r *MySQLRepo) List(ctx context.Context, role model.Role, before int64, count int) ([]Letter, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT id,subject,grants_json,created_at,claimed_at,ranked FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND id<? ORDER BY id DESC LIMIT ?`, role.OriginServerID, role.RoleID, before, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Letter, 0, count)
	for rows.Next() {
		letter, err := scanLetter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, letter)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(...any) error }

func scanLetter(row scanner) (Letter, error) {
	var letter Letter
	var raw []byte
	var claimed sql.NullTime
	if err := row.Scan(&letter.ID, &letter.Subject, &raw, &letter.CreatedAt, &claimed, &letter.Ranked); err != nil {
		return Letter{}, err
	}
	if err := json.Unmarshal(raw, &letter.Grants); err != nil {
		return Letter{}, err
	}
	if claimed.Valid {
		letter.ClaimedAt = &claimed.Time
	}
	return letter, nil
}

func (r *MySQLRepo) Lock(ctx context.Context, role model.Role, id int64) (Letter, error) {
	letter, err := scanLetter(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,subject,grants_json,created_at,claimed_at,ranked FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND id=? FOR UPDATE`, role.OriginServerID, role.RoleID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Letter{}, ErrNotFound
	}
	return letter, err
}

func (r *MySQLRepo) SetClaimed(ctx context.Context, role model.Role, id int64, at time.Time) error {
	update, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE game_mail SET claimed_at=? WHERE origin_server_id=? AND role_id=? AND id=? AND claimed_at IS NULL`, at, role.OriginServerID, role.RoleID, id)
	if err != nil {
		return err
	}
	n, err := update.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}
