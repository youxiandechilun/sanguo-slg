package activity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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

func (r *MySQLRepo) WithRole(ctx context.Context, role model.Role, work roleWork) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		const lock = `SELECT g.opened_at FROM players p
			JOIN game_servers g ON g.server_id=p.origin_server_id
			WHERE p.player_id=? AND p.origin_server_id=? AND p.server_id=? FOR UPDATE OF p`
		var opened time.Time
		err := dbtx.Queryer(tx, r.db).QueryRowContext(tx, lock, role.RoleID, role.OriginServerID, role.ServerID).Scan(&opened)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return work(tx, opened.UTC())
	})
}

func (r *MySQLRepo) LoadStates(ctx context.Context, role model.Role, keys []stateKey) (map[stateKey]playerState, error) {
	states := make(map[stateKey]playerState, len(keys))
	if len(keys) == 0 {
		return states, nil
	}
	var query strings.Builder
	query.WriteString(`SELECT id,activity_id,cycle_key,state_json FROM activity_player_states
		WHERE origin_server_id=? AND role_id=? AND (activity_id,cycle_key) IN (`)
	args := make([]any, 0, 2+2*len(keys))
	args = append(args, role.OriginServerID, role.RoleID)
	for i, key := range keys {
		if i > 0 {
			query.WriteByte(',')
		}
		query.WriteString("(?,?)")
		args = append(args, key.ActivityID, key.CycleKey)
	}
	query.WriteByte(')')
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key stateKey
		var state playerState
		var raw []byte
		if err := rows.Scan(&state.ID, &key.ActivityID, &key.CycleKey, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &state); err != nil {
			return nil, fmt.Errorf("decode activity state %q: %w", key.ActivityID, err)
		}
		states[key] = state
	}
	return states, rows.Err()
}

func (r *MySQLRepo) SaveStates(ctx context.Context, role model.Role, states map[stateKey]playerState, at time.Time) error {
	if len(states) == 0 {
		return nil
	}
	var query strings.Builder
	query.WriteString(`INSERT INTO activity_player_states (id,server_id,origin_server_id,role_id,activity_id,cycle_key,state_json,updated_at) VALUES `)
	args := make([]any, 0, 8*len(states))
	for i, key := range sortedStateKeys(states) {
		state := states[key]
		if i > 0 {
			query.WriteByte(',')
		}
		query.WriteString("(?,?,?,?,?,?,?,?)")
		body, err := json.Marshal(state)
		if err != nil {
			return err
		}
		if state.ID == 0 {
			state.ID, err = r.ids.Next()
			if err != nil {
				return err
			}
		}
		args = append(args, state.ID, role.ServerID, role.OriginServerID, role.RoleID, key.ActivityID, key.CycleKey, string(body), at.UTC())
	}
	query.WriteString(` AS incoming ON DUPLICATE KEY UPDATE server_id=incoming.server_id,state_json=incoming.state_json,updated_at=incoming.updated_at`)
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query.String(), args...)
	return err
}

func (r *MySQLRepo) EventReceipt(ctx context.Context, role model.Role, key string) ([32]byte, bool, error) {
	const query = `SELECT fingerprint FROM activity_event_receipts WHERE origin_server_id=? AND role_id=? AND event_id=?`
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&raw)
	return scanDigest(raw, err)
}

func (r *MySQLRepo) SaveEventReceipt(ctx context.Context, role model.Role, key string, digest [32]byte, at time.Time) error {
	const query = `INSERT INTO activity_event_receipts (id,server_id,origin_server_id,role_id,event_id,fingerprint,occurred_at)
		VALUES (?,?,?,?,?,?,?)`
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, id, role.ServerID, role.OriginServerID, role.RoleID, key, digest[:], at.UTC())
	return err
}

func (r *MySQLRepo) ActionReceipt(ctx context.Context, role model.Role, key string) (actionReceipt, bool, error) {
	const query = `SELECT fingerprint,result_json FROM activity_action_receipts WHERE origin_server_id=? AND role_id=? AND request_id=?`
	var raw, body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&raw, &body)
	digest, found, err := scanDigest(raw, err)
	if err != nil || !found {
		return actionReceipt{}, found, err
	}
	var result ActionResult
	err = json.Unmarshal(body, &result)
	return actionReceipt{digest, result}, true, err
}

func (r *MySQLRepo) SaveActionReceipt(ctx context.Context, role model.Role, receipt actionReceipt, at time.Time) error {
	const query = `INSERT INTO activity_action_receipts (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json,created_at)
		VALUES (?,?,?,?,?,?,?,?)`
	body, err := json.Marshal(receipt.Result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, id, role.ServerID, role.OriginServerID, role.RoleID,
		receipt.Result.RequestID, receipt.Digest[:], string(body), at.UTC())
	return err
}

func scanDigest(raw []byte, err error) ([32]byte, bool, error) {
	var digest [32]byte
	if errors.Is(err, sql.ErrNoRows) {
		return digest, false, nil
	}
	if err != nil {
		return digest, false, err
	}
	if len(raw) != len(digest) {
		return digest, false, fmt.Errorf("activity receipt fingerprint has invalid length")
	}
	copy(digest[:], raw)
	return digest, true, nil
}
