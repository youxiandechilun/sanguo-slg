package pve

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo {
	return &MySQLRepo{db: db, ids: ids}
}

func (r *MySQLRepo) Transact(ctx context.Context, role model.Role, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		var id int64
		err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT player_id FROM players
			WHERE player_id=? AND server_id=? AND origin_server_id=? FOR UPDATE`, role.RoleID, role.ServerID, role.OriginServerID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return fn(ctx)
	})
}

func (r *MySQLRepo) Get(ctx context.Context, role model.Role, mode, key string) ([]byte, error) {
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT state_json FROM pve_records
		WHERE origin_server_id=? AND role_id=? AND mode=? AND record_key=?`, role.OriginServerID, role.RoleID, mode, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return raw, err
}

func (r *MySQLRepo) Put(ctx context.Context, role model.Role, mode, key string, raw []byte) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO pve_records (id,server_id,origin_server_id,role_id,mode,record_key,state_json)
		VALUES (?,?,?,?,?,?,?) AS updated ON DUPLICATE KEY UPDATE server_id=updated.server_id,state_json=updated.state_json`, id, role.ServerID, role.OriginServerID, role.RoleID, mode, key, raw)
	return err
}

func (r *MySQLRepo) FindReceipt(ctx context.Context, role model.Role, requestID string) (Receipt, bool, error) {
	var entry Receipt
	var hash, raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT mode,fingerprint,result_json FROM pve_receipts
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, requestID).Scan(&entry.Mode, &hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return entry, false, nil
	}
	if err != nil {
		return entry, false, err
	}
	if len(hash) != len(entry.Fingerprint) {
		return entry, false, errors.New("invalid stored PVE fingerprint")
	}
	copy(entry.Fingerprint[:], hash)
	if err = json.Unmarshal(raw, &entry.Result); err != nil {
		return entry, false, err
	}
	return entry, true, nil
}

func (r *MySQLRepo) SaveReceipt(ctx context.Context, role model.Role, requestID string, entry Receipt) error {
	data, err := json.Marshal(entry.Result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO pve_receipts (id,server_id,origin_server_id,role_id,mode,request_id,fingerprint,result_json)
		VALUES (?,?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, entry.Mode, requestID, entry.Fingerprint[:], data)
	return err
}
