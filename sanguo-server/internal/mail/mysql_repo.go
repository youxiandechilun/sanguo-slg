package mail

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct{ db *sql.DB }

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

// RankedReward reads the original delivery proof by request key, including
// expired letters. The inbox-facing APIs still enforce their retention policy.
func (r *MySQLRepo) RankedReward(ctx context.Context, role model.Role, key string) ([]inventory.Delta, bool, error) {
	const query = `SELECT grants_json FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND request_id=? AND ranked=TRUE`
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var grants []inventory.Delta
	if err := json.Unmarshal(raw, &grants); err != nil {
		return nil, false, err
	}
	return grants, true, nil
}

const activeLetter = `(expires_at IS NULL OR expires_at>? OR
	(claimed_at IS NULL AND category IN ('purchase','merge') AND JSON_LENGTH(grants_json)>0))`

func (r *MySQLRepo) UnreadCount(ctx context.Context, role model.Role, now time.Time, ranked bool) (int, error) {
	var count int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND ranked=? AND claimed_at IS NULL AND `+activeLetter,
		role.OriginServerID, role.RoleID, ranked, now).Scan(&count)
	return count, err
}

func (r *MySQLRepo) Enqueue(ctx context.Context, role model.Role, incoming delivery) error {
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		tx := dbtx.Queryer(ctx, r.db)
		ranked := incoming.Category == CategoryRankReward
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_mail
			(id,server_id,origin_server_id,role_id,request_id,fingerprint,subject,grants_json,created_at,ranked,category,expires_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`,
			incoming.ID, role.ServerID, role.OriginServerID, role.RoleID, incoming.Key, incoming.Hash[:], incoming.Subject,
			incoming.Payload, incoming.Created, ranked, incoming.Category, incoming.Expiry); err != nil {
			return err
		}
		var previous []byte
		var wasRanked bool
		var category sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT fingerprint,ranked,category FROM game_mail
			WHERE origin_server_id=? AND role_id=? AND request_id=?`,
			role.OriginServerID, role.RoleID, incoming.Key).Scan(&previous, &wasRanked, &category); err != nil {
			return err
		}
		if !bytes.Equal(previous, incoming.Hash[:]) {
			return ErrConflict
		}
		update, err := refineCategory(Category(category.String), wasRanked, incoming.Category)
		if err != nil || !update {
			return err
		}
		// A more specific retry can supply a category without changing historical deadlines.
		_, err = tx.ExecContext(ctx, `UPDATE game_mail SET ranked=?,category=?
			WHERE origin_server_id=? AND role_id=? AND request_id=?`,
			ranked, incoming.Category, role.OriginServerID, role.RoleID, incoming.Key)
		return err
	})
}

func refineCategory(current Category, ranked bool, requested Category) (bool, error) {
	if requested == CategorySystem || current == requested {
		return false, nil
	}
	if ranked && requested != CategoryRankReward || current != "" && current != CategorySystem {
		return false, ErrConflict
	}
	return true, nil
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

const letterFields = `id,subject,grants_json,created_at,claimed_at,ranked,category,expires_at`

func (r *MySQLRepo) List(ctx context.Context, role model.Role, now time.Time, before int64, count int) ([]Letter, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT `+letterFields+` FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND id<? AND `+activeLetter+` ORDER BY id DESC LIMIT ?`,
		role.OriginServerID, role.RoleID, before, now, count)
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
	var claimed, expiry sql.NullTime
	var category sql.NullString
	if err := row.Scan(&letter.ID, &letter.Subject, &raw, &letter.CreatedAt, &claimed, &letter.Ranked, &category, &expiry); err != nil {
		return Letter{}, err
	}
	if err := json.Unmarshal(raw, &letter.Grants); err != nil {
		return Letter{}, err
	}
	if claimed.Valid {
		letter.ClaimedAt = &claimed.Time
	}
	letter.Category = Category(category.String)
	if expiry.Valid {
		letter.ExpiresAt = &expiry.Time
	}
	return letter, nil
}

func (r *MySQLRepo) Lock(ctx context.Context, role model.Role, now time.Time, id int64) (Letter, error) {
	letter, err := scanLetter(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT `+letterFields+` FROM game_mail
		WHERE origin_server_id=? AND role_id=? AND id=? AND `+activeLetter+` FOR UPDATE`, role.OriginServerID, role.RoleID, id, now))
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
