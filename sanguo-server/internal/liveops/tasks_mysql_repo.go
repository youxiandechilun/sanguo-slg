package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type taskIDGenerator interface{ Next() (int64, error) }

type TaskMySQLRepo struct {
	db  *sql.DB
	ids taskIDGenerator
}

func NewTaskMySQLRepo(db *sql.DB, ids taskIDGenerator) *TaskMySQLRepo {
	return &TaskMySQLRepo{db: db, ids: ids}
}

func (r *TaskMySQLRepo) WithTaskRole(ctx context.Context, role model.Role, fn taskTransaction) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		var created time.Time
		err := dbtx.Queryer(tx, r.db).QueryRowContext(tx, `SELECT created_at FROM players
			WHERE player_id=? AND origin_server_id=? AND server_id=? FOR UPDATE`,
			role.RoleID, role.OriginServerID, role.ServerID).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTaskNotFound
		}
		if err != nil {
			return err
		}
		return fn(tx, created.UTC())
	})
}

func (r *TaskMySQLRepo) TaskProfile(ctx context.Context, role model.Role) (taskProfile, error) {
	var out taskProfile
	var body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,opening_end_seconds,opening_closed,profile_json
		FROM liveops_task_profiles WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).
		Scan(&out.ID, &out.EndUnix, &out.Closed, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

func (r *TaskMySQLRepo) PutTaskProfile(ctx context.Context, role model.Role, value taskProfile) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	db := dbtx.Queryer(ctx, r.db)
	if value.ID > 0 {
		_, err = db.ExecContext(ctx, `UPDATE liveops_task_profiles SET server_id=?,opening_end_seconds=?,opening_closed=?,profile_json=?
			WHERE origin_server_id=? AND role_id=?`, role.ServerID, value.EndUnix, value.Closed, string(data), role.OriginServerID, role.RoleID)
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO liveops_task_profiles(id,server_id,origin_server_id,role_id,opening_end_seconds,opening_closed,profile_json)
		VALUES(?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, value.EndUnix, value.Closed, string(data))
	return err
}

func (r *TaskMySQLRepo) TaskDay(ctx context.Context, role model.Role, day int) (taskDaily, error) {
	var out taskDaily
	var body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,progress_json FROM liveops_task_days
		WHERE origin_server_id=? AND role_id=? AND business_day=?`, role.OriginServerID, role.RoleID, day).Scan(&out.ID, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

func (r *TaskMySQLRepo) PutTaskDay(ctx context.Context, role model.Role, day int, value taskDaily) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	db := dbtx.Queryer(ctx, r.db)
	if value.ID > 0 {
		_, err = db.ExecContext(ctx, `UPDATE liveops_task_days SET server_id=?,progress_json=?
			WHERE origin_server_id=? AND role_id=? AND business_day=?`, role.ServerID, string(raw), role.OriginServerID, role.RoleID, day)
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO liveops_task_days(id,server_id,origin_server_id,role_id,business_day,progress_json)
		VALUES(?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, day, string(raw))
	return err
}

func (r *TaskMySQLRepo) TaskEvent(ctx context.Context, role model.Role, key string) ([32]byte, bool, error) {
	var fingerprint [32]byte
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint FROM liveops_task_events
		WHERE origin_server_id=? AND role_id=? AND event_id=?`, role.OriginServerID, role.RoleID, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return fingerprint, false, nil
	}
	if err != nil {
		return fingerprint, false, err
	}
	if len(raw) != len(fingerprint) {
		return fingerprint, false, ErrTaskConflict
	}
	copy(fingerprint[:], raw)
	return fingerprint, true, nil
}

func (r *TaskMySQLRepo) PutTaskEvent(ctx context.Context, role model.Role, key string, at time.Time, fingerprint [32]byte) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO liveops_task_events(id,server_id,origin_server_id,role_id,event_id,event_at,fingerprint)
		VALUES(?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, at.UTC(), fingerprint[:])
	return err
}

func (r *TaskMySQLRepo) NewTaskSubject(ctx context.Context, role model.Role, metric TaskMetric, subject string) (bool, error) {
	var current int64
	db := dbtx.Queryer(ctx, r.db)
	err := db.QueryRowContext(ctx, `SELECT id FROM liveops_task_uniques WHERE origin_server_id=? AND role_id=? AND metric=? AND subject=?`,
		role.OriginServerID, role.RoleID, metric, subject).Scan(&current)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	id, err := r.ids.Next()
	if err != nil {
		return false, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO liveops_task_uniques(id,server_id,origin_server_id,role_id,metric,subject) VALUES(?,?,?,?,?,?)`,
		id, role.ServerID, role.OriginServerID, role.RoleID, metric, subject)
	return err == nil, err
}

func (r *TaskMySQLRepo) TaskReceipt(ctx context.Context, role model.Role, key string) ([32]byte, TaskClaimResult, bool, error) {
	var fingerprint [32]byte
	var result TaskClaimResult
	var hash, raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint,result_json FROM liveops_task_receipts
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return fingerprint, result, false, nil
	}
	if err != nil {
		return fingerprint, result, false, err
	}
	if len(hash) != len(fingerprint) {
		return fingerprint, result, false, ErrTaskConflict
	}
	copy(fingerprint[:], hash)
	err = json.Unmarshal(raw, &result)
	return fingerprint, result, err == nil, err
}

func (r *TaskMySQLRepo) PutTaskReceipt(ctx context.Context, role model.Role, key string, fingerprint [32]byte, result TaskClaimResult) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO liveops_task_receipts(id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
		VALUES(?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, fingerprint[:], string(raw))
	return err
}

func (r *TaskMySQLRepo) DueTaskRoles(ctx context.Context, server, until, after int64, limit int) ([]model.Role, error) {
	const query = `SELECT origin_server_id,role_id FROM liveops_task_profiles
		WHERE server_id=? AND opening_closed=FALSE AND opening_end_seconds<=? AND role_id>? ORDER BY role_id LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, until, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Role, 0, limit)
	for rows.Next() {
		role := model.Role{ServerID: server}
		if err := rows.Scan(&role.OriginServerID, &role.RoleID); err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}
