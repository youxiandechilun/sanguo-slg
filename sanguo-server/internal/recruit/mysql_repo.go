package recruit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db *sql.DB
}

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

func (r *MySQLRepo) Transact(ctx context.Context, role model.Role, run func(context.Context, int) error) error {
	if role.ServerID <= 0 || role.OriginServerID <= 0 || role.RoleID <= 0 {
		return ErrRoleUnavailable
	}
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		const query = `SELECT adv_pity_cnt FROM players WHERE player_id = ? AND server_id = ? AND origin_server_id = ? FOR UPDATE`
		var legacyRed int
		err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.RoleID, role.ServerID, role.OriginServerID).Scan(&legacyRed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRoleUnavailable
		}
		if err != nil {
			return fmt.Errorf("lock recruit role: %w", err)
		}
		return run(ctx, legacyRed)
	})
}

func (r *MySQLRepo) FindReceipt(ctx context.Context, role model.Role, scope requestScope, requestID string) (Receipt, bool, error) {
	const query = `SELECT id, request_scope, request_id, request_hash, hall_id, tutorial_trigger, result_json
		FROM recruit_receipts WHERE origin_server_id = ? AND role_id = ? AND request_scope = ? AND request_id = ?`
	row := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, scope, requestID)
	return scanReceipt(row)
}

func (r *MySQLRepo) FindTutorialReceipt(ctx context.Context, role model.Role, hall HallID, tutorial string) (Receipt, bool, error) {
	const query = `SELECT id, request_scope, request_id, request_hash, hall_id, tutorial_trigger, result_json
		FROM recruit_receipts WHERE origin_server_id = ? AND role_id = ? AND hall_id = ? AND tutorial_trigger = ?`
	row := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, hall, tutorial)
	return scanReceipt(row)
}

func scanReceipt(row *sql.Row) (Receipt, bool, error) {
	var receipt Receipt
	var hall, tutorial sql.NullString
	var hash, result []byte
	err := row.Scan(&receipt.ID, &receipt.Scope, &receipt.RequestID, &hash, &hall, &tutorial, &result)
	if errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, false, nil
	}
	if err != nil {
		return Receipt{}, false, fmt.Errorf("read recruit receipt: %w", err)
	}
	if len(hash) != len(receipt.Hash) {
		return Receipt{}, false, fmt.Errorf("invalid stored recruit request hash")
	}
	copy(receipt.Hash[:], hash)
	receipt.HallID = HallID(hall.String)
	receipt.Tutorial = tutorial.String
	if err := json.Unmarshal(result, &receipt.Result); err != nil {
		return Receipt{}, false, fmt.Errorf("decode recruit receipt: %w", err)
	}
	return receipt, true, nil
}

func (r *MySQLRepo) SaveReceipt(ctx context.Context, role model.Role, receipt Receipt) error {
	const query = `INSERT INTO recruit_receipts
		(id, server_id, origin_server_id, role_id, request_scope, request_id, request_hash, hall_id, tutorial_trigger, result_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	result, err := json.Marshal(receipt.Result)
	if err != nil {
		return fmt.Errorf("encode recruit receipt: %w", err)
	}
	hall := sql.NullString{String: string(receipt.HallID), Valid: receipt.HallID != ""}
	tutorial := sql.NullString{String: receipt.Tutorial, Valid: receipt.Tutorial != ""}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, receipt.ID, role.ServerID, role.OriginServerID, role.RoleID,
		receipt.Scope, receipt.RequestID, receipt.Hash[:], hall, tutorial, string(result))
	if err != nil {
		return fmt.Errorf("save recruit receipt: %w", err)
	}
	return nil
}

func (r *MySQLRepo) LoadHall(ctx context.Context, role model.Role, hall HallID) (HallState, error) {
	const query = `SELECT id, pity_blue, pity_purple, pity_red, copper_date, copper_used
		FROM recruit_hall_state WHERE origin_server_id = ? AND role_id = ? AND hall_id = ?`
	var state HallState
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, hall).Scan(
		&state.ID, &state.Pity.Blue, &state.Pity.Purple, &state.Pity.Red, &state.CopperDate, &state.CopperUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return HallState{}, nil
	}
	if err != nil {
		return HallState{}, fmt.Errorf("load recruit state: %w", err)
	}
	return state, nil
}

func (r *MySQLRepo) SaveHall(ctx context.Context, role model.Role, hall HallID, state HallState, first bool) error {
	const insert = `INSERT INTO recruit_hall_state
		(id, server_id, origin_server_id, role_id, hall_id, pity_blue, pity_purple, pity_red, copper_date, copper_used)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	const update = `UPDATE recruit_hall_state SET server_id = ?, pity_blue = ?, pity_purple = ?, pity_red = ?, copper_date = ?, copper_used = ?
		WHERE id = ? AND origin_server_id = ? AND role_id = ? AND hall_id = ?`
	executor := dbtx.Queryer(ctx, r.db)
	var err error
	if first {
		_, err = executor.ExecContext(ctx, insert, state.ID, role.ServerID, role.OriginServerID, role.RoleID, hall,
			state.Pity.Blue, state.Pity.Purple, state.Pity.Red, state.CopperDate, state.CopperUsed)
	} else {
		_, err = executor.ExecContext(ctx, update, role.ServerID, state.Pity.Blue, state.Pity.Purple, state.Pity.Red,
			state.CopperDate, state.CopperUsed, state.ID, role.OriginServerID, role.RoleID, hall)
	}
	if err != nil {
		return fmt.Errorf("save recruit state: %w", err)
	}
	return nil
}

func (r *MySQLRepo) FindOwned(ctx context.Context, role model.Role, generalIDs []int) (map[int]OwnedGeneral, error) {
	owned := make(map[int]OwnedGeneral, len(generalIDs))
	if len(generalIDs) == 0 {
		return owned, nil
	}
	if len(generalIDs) > maxDrawCount {
		return nil, ErrInvalid
	}
	const query = `SELECT id, general_cfg_id, star FROM player_generals WHERE player_id = ? AND general_cfg_id IN (`
	var args [maxDrawCount + 1]any
	args[0] = role.RoleID
	for i, id := range generalIDs {
		args[i+1] = id
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query+strings.Repeat("?,", len(generalIDs)-1)+"?)", args[:len(generalIDs)+1]...)
	if err != nil {
		return nil, fmt.Errorf("query recruit roster: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry OwnedGeneral
		if err := rows.Scan(&entry.InstanceID, &entry.GeneralID, &entry.Star); err != nil {
			return nil, fmt.Errorf("read recruit roster: %w", err)
		}
		owned[entry.GeneralID] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recruit roster: %w", err)
	}
	return owned, nil
}

func (r *MySQLRepo) InsertGenerals(ctx context.Context, role model.Role, generals []OwnedGeneral) error {
	if len(generals) == 0 || len(generals) > maxDrawCount {
		return ErrInvalid
	}
	const query = `INSERT INTO player_generals (id, server_id, player_id, general_cfg_id, star) VALUES `
	var params [maxDrawCount * 5]any
	args := params[:0]
	for _, g := range generals {
		args = append(args, g.InstanceID, role.ServerID, role.RoleID, g.GeneralID, g.Star)
	}
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query+strings.Repeat("(?, ?, ?, ?, ?),", len(generals)-1)+"(?, ?, ?, ?, ?)", args...)
	if err != nil {
		return fmt.Errorf("insert recruited generals: %w", err)
	}
	return nil
}

func (r *MySQLRepo) UpdateStars(ctx context.Context, role model.Role, generalID, previous, target int) error {
	const query = `UPDATE player_generals SET server_id = ?, star = ? WHERE player_id = ? AND general_cfg_id = ? AND star = ?`
	result, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, role.ServerID, target, role.RoleID, generalID, previous)
	if err != nil {
		return fmt.Errorf("update general stars: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count general star updates: %w", err)
	}
	if changed != 1 {
		return ErrConflict
	}
	return nil
}
