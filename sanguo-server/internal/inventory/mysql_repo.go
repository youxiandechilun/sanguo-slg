package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo {
	return &MySQLRepo{db: db, ids: ids}
}

func (r *MySQLRepo) Within(ctx context.Context, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, fn)
}

func (r *MySQLRepo) LockWallet(ctx context.Context, role Role) (Wallet, error) {
	const query = `SELECT dragon_jade, gold, copper, sheji_coins, sandtable_merit, imperial_seal, stamina
FROM players WHERE player_id = ? AND server_id = ? AND origin_server_id = ? FOR UPDATE`
	row := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.RoleID, role.ServerID, role.OriginServerID)
	var wallet Wallet
	if err := row.Scan(&wallet[0], &wallet[1], &wallet[2], &wallet[3], &wallet[4], &wallet[5], &wallet[6]); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Wallet{}, ErrNotFound
		}
		return Wallet{}, fmt.Errorf("inventory: lock wallet: %w", err)
	}
	return wallet, nil
}

func (r *MySQLRepo) FindReceipt(ctx context.Context, role Role, requestID string) ([32]byte, bool, error) {
	const query = `SELECT fingerprint FROM inventory_receipts
WHERE origin_server_id = ? AND player_id = ? AND request_id = ? FOR UPDATE`
	row := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, requestID)
	var encoded []byte
	var fingerprint [32]byte
	if err := row.Scan(&encoded); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fingerprint, false, nil
		}
		return fingerprint, false, fmt.Errorf("inventory: read receipt: %w", err)
	}
	if len(encoded) != len(fingerprint) {
		return fingerprint, false, fmt.Errorf("inventory: invalid fingerprint size for role %d", role.RoleID)
	}
	copy(fingerprint[:], encoded)
	return fingerprint, true, nil
}

func (r *MySQLRepo) Stacks(ctx context.Context, role Role, assets []string) ([]Balance, error) {
	query := `SELECT asset_code, amount FROM inventory_stacks WHERE origin_server_id = ? AND player_id = ?`
	args := make([]any, 0, 2+len(assets))
	args = append(args, role.OriginServerID, role.RoleID)
	if len(assets) > 0 {
		query += ` AND asset_code IN ` + placeholders(len(assets), 1)
		for _, asset := range assets {
			args = append(args, asset)
		}
	}
	query += ` ORDER BY asset_code FOR UPDATE`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("inventory: read stacks: %w", err)
	}
	defer rows.Close()
	var balances []Balance
	for rows.Next() {
		var b Balance
		if err := rows.Scan(&b.Asset, &b.Amount); err != nil {
			return nil, fmt.Errorf("inventory: scan stack: %w", err)
		}
		balances = append(balances, b)
	}
	return balances, rows.Err()
}

func (r *MySQLRepo) ListOverflow(ctx context.Context, role Role, now time.Time, afterID int64, limit int) ([]Parcel, error) {
	const query = `SELECT id, asset_code, amount, expires_at FROM inventory_overflow
WHERE origin_server_id = ? AND player_id = ? AND expires_at > ? AND id > ?
ORDER BY id LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, now, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("inventory: list overflow mail: %w", err)
	}
	defer rows.Close()
	var parcels []Parcel
	for rows.Next() {
		var parcel Parcel
		if err := rows.Scan(&parcel.ID, &parcel.Asset, &parcel.Amount, &parcel.ExpiresAt); err != nil {
			return nil, fmt.Errorf("inventory: scan overflow mail: %w", err)
		}
		parcels = append(parcels, parcel)
	}
	return parcels, rows.Err()
}

func (r *MySQLRepo) Overflow(ctx context.Context, role Role, now time.Time, parcelID int64) (Parcel, error) {
	const query = `SELECT id, asset_code, amount, expires_at FROM inventory_overflow
WHERE id = ? AND origin_server_id = ? AND player_id = ? AND expires_at > ? FOR UPDATE`
	row := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, parcelID, role.OriginServerID, role.RoleID, now)
	var parcel Parcel
	if err := row.Scan(&parcel.ID, &parcel.Asset, &parcel.Amount, &parcel.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Parcel{}, ErrNotFound
		}
		return Parcel{}, fmt.Errorf("inventory: load overflow mail: %w", err)
	}
	return parcel, nil
}

func (r *MySQLRepo) Store(ctx context.Context, role Role, receipt Receipt, change Mutation) error {
	queries := dbtx.Queryer(ctx, r.db)
	receiptID, err := r.ids.Next()
	if err != nil {
		return fmt.Errorf("inventory: allocate receipt id: %w", err)
	}
	const insertReceipt = `INSERT INTO inventory_receipts
(id, server_id, origin_server_id, player_id, request_id, fingerprint, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
	if _, err := queries.ExecContext(ctx, insertReceipt, receiptID, role.ServerID, role.OriginServerID, role.RoleID,
		receipt.RequestID, receipt.Fingerprint[:], receipt.At); err != nil {
		return fmt.Errorf("inventory: write receipt: %w", err)
	}
	if change.Wallet != nil {
		const updateWallet = `UPDATE players SET dragon_jade = ?, gold = ?, copper = ?, sheji_coins = ?,
sandtable_merit = ?, imperial_seal = ?, stamina = ?
WHERE player_id = ? AND server_id = ? AND origin_server_id = ?`
		w := change.Wallet
		if _, err := queries.ExecContext(ctx, updateWallet, w[0], w[1], w[2], w[3], w[4], w[5], w[6],
			role.RoleID, role.ServerID, role.OriginServerID); err != nil {
			return fmt.Errorf("inventory: update wallet: %w", err)
		}
	}
	if err := r.storeStacks(ctx, role, change.Stacks); err != nil {
		return err
	}
	if err := r.storeOverflow(ctx, role, receipt.RequestID, change.Overflow, change.Claim); err != nil {
		return err
	}
	return r.storeLedger(ctx, role, receipt, change)
}

func (r *MySQLRepo) storeStacks(ctx context.Context, role Role, stacks []Balance) error {
	if len(stacks) == 0 {
		return nil
	}
	queries := dbtx.Queryer(ctx, r.db)
	upsert := make([]any, 0, len(stacks)*6)
	deletes := make([]any, 2, 2+len(stacks))
	deletes[0], deletes[1] = role.OriginServerID, role.RoleID
	for _, stack := range stacks {
		if stack.Amount == 0 {
			deletes = append(deletes, stack.Asset)
			continue
		}
		id, err := r.ids.Next()
		if err != nil {
			return fmt.Errorf("inventory: allocate stack id: %w", err)
		}
		upsert = append(upsert, id, role.ServerID, role.OriginServerID, role.RoleID, stack.Asset, stack.Amount)
	}
	if len(upsert) > 0 {
		query := `INSERT INTO inventory_stacks (id, server_id, origin_server_id, player_id, asset_code, amount)
VALUES ` + placeholders(6, len(upsert)/6) + `
ON DUPLICATE KEY UPDATE amount = VALUES(amount), server_id = VALUES(server_id)`
		if _, err := queries.ExecContext(ctx, query, upsert...); err != nil {
			return fmt.Errorf("inventory: write stacks: %w", err)
		}
	}
	if len(deletes) > 2 {
		query := `DELETE FROM inventory_stacks WHERE origin_server_id = ? AND player_id = ? AND asset_code IN ` +
			placeholders(len(deletes)-2, 1)
		if _, err := queries.ExecContext(ctx, query, deletes...); err != nil {
			return fmt.Errorf("inventory: delete empty stacks: %w", err)
		}
	}
	return nil
}

func (r *MySQLRepo) storeOverflow(ctx context.Context, role Role, requestID string, grants []Parcel, claim *Parcel) error {
	queries := dbtx.Queryer(ctx, r.db)
	if len(grants) > 0 {
		values := make([]any, 0, len(grants)*8)
		for i, grant := range grants {
			id, err := r.ids.Next()
			if err != nil {
				return fmt.Errorf("inventory: allocate overflow mail id: %w", err)
			}
			values = append(values, id, role.ServerID, role.OriginServerID, role.RoleID,
				grant.Asset, grant.Amount, grant.ExpiresAt, requestID)
			grants[i].ID = id
		}
		query := `INSERT INTO inventory_overflow (id, server_id, origin_server_id, player_id, asset_code,
amount, expires_at, source_request_id) VALUES ` + placeholders(8, len(grants))
		if _, err := queries.ExecContext(ctx, query, values...); err != nil {
			return fmt.Errorf("inventory: insert overflow mail: %w", err)
		}
	}
	if claim == nil {
		return nil
	}
	const whereRoleParcel = ` WHERE origin_server_id = ? AND player_id = ? AND id = ?`
	var result sql.Result
	var err error
	if claim.Amount == 0 {
		result, err = queries.ExecContext(ctx, `DELETE FROM inventory_overflow`+whereRoleParcel,
			role.OriginServerID, role.RoleID, claim.ID)
	} else {
		result, err = queries.ExecContext(ctx, `UPDATE inventory_overflow SET amount = ?, server_id = ?`+whereRoleParcel,
			claim.Amount, role.ServerID, role.OriginServerID, role.RoleID, claim.ID)
	}
	if err != nil {
		return fmt.Errorf("inventory: record overflow claim: %w", err)
	}
	written, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("inventory: verify overflow claim: %w", err)
	}
	if written != 1 {
		return ErrConflict
	}
	return nil
}

func (r *MySQLRepo) storeLedger(ctx context.Context, role Role, receipt Receipt, change Mutation) error {
	if len(change.Lines) == 0 {
		return nil
	}
	args := make([]any, 0, len(change.Lines)*13)
	var creditedParcels int
	for i, line := range change.Lines {
		id, err := r.ids.Next()
		if err != nil {
			return fmt.Errorf("inventory: allocate ledger id: %w", err)
		}
		var refID sql.NullString
		if change.Claim != nil {
			refID = sql.NullString{String: strconv.FormatInt(change.Claim.ID, 10), Valid: true}
		} else if line.Scope == scopeOverflow && line.Amount > 0 {
			if creditedParcels >= len(change.Overflow) {
				return fmt.Errorf("inventory: overflow ledger line has no parcel")
			}
			refID = sql.NullString{String: strconv.FormatInt(change.Overflow[creditedParcels].ID, 10), Valid: true}
			creditedParcels++
		}
		args = append(args, id, role.ServerID, role.OriginServerID, role.RoleID, receipt.RequestID, i+1,
			line.Asset, line.Amount, line.Balance, line.Scope, receipt.Reason, refID, receipt.At)
	}
	query := `INSERT INTO currency_ledger
(id, server_id, origin_server_id, player_id, request_id, line_no, currency_type, delta, balance_after, balance_scope, reason, ref_id, created_at)
VALUES ` + placeholders(13, len(change.Lines))
	if _, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("inventory: write ledger: %w", err)
	}
	return nil
}

func placeholders(columns, rows int) string {
	row := "(" + strings.Repeat("?,", columns-1) + "?)"
	return strings.Repeat(row+",", rows-1) + row
}
