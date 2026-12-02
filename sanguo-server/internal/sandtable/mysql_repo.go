package sandtable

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
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo { return &MySQLRepo{db, ids} }

func (r *MySQLRepo) Within(ctx context.Context, work func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, work)
}

func (r *MySQLRepo) Week(ctx context.Context, server int64, week int, create bool) (WeekRecord, error) {
	executor := dbtx.Queryer(ctx, r.db)
	const selectWeek = `SELECT id,shard_count,prepared,cancelled FROM sandtable_weeks WHERE server_id=? AND week_key=? FOR UPDATE`
	var out WeekRecord
	out.Server, out.Week = server, week
	read := func() error {
		return executor.QueryRowContext(ctx, selectWeek, server, week).Scan(&out.ID, &out.Shards, &out.Prepared, &out.Cancelled)
	}
	err := read()
	if errors.Is(err, sql.ErrNoRows) && create {
		id, nextErr := r.ids.Next()
		if nextErr != nil {
			return out, nextErr
		}
		if _, err = executor.ExecContext(ctx, `INSERT INTO sandtable_weeks(id,server_id,week_key) VALUES(?,?,?) ON DUPLICATE KEY UPDATE week_key=week_key`, id, server, week); err != nil {
			return out, err
		}
		err = read()
	}
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

func (r *MySQLRepo) SaveWeek(ctx context.Context, row WeekRecord) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sandtable_weeks SET shard_count=?,prepared=?,cancelled=? WHERE id=? AND server_id=?`, row.Shards, row.Prepared, row.Cancelled, row.ID, row.Server)
	return err
}

func (r *MySQLRepo) Ticket(ctx context.Context, role model.Role, week int) (Ticket, error) {
	const query = `SELECT id,server_id,shard_number,body FROM sandtable_signups WHERE origin_server_id=? AND role_id=? AND week_key=?`
	var raw []byte
	var out Ticket
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, week).Scan(&out.ID, &out.Server, &out.Shard, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out.Signup); err != nil {
		return Ticket{}, fmt.Errorf("decode sandtable signup: %w", err)
	}
	return out, nil
}

func (r *MySQLRepo) SaveSignup(ctx context.Context, week int, signup Signup) error {
	body, err := json.Marshal(signup)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	const query = `INSERT INTO sandtable_signups(id,server_id,week_key,origin_server_id,role_id,body) VALUES(?,?,?,?,?,?)
	AS incoming ON DUPLICATE KEY UPDATE body=IF(sandtable_signups.shard_number=0, incoming.body, sandtable_signups.body)`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, id, signup.Role.ServerID, week, signup.Role.OriginServerID, signup.Role.RoleID, body)
	return err
}

func (r *MySQLRepo) SignupCount(ctx context.Context, server int64, week int) (int, error) {
	var count int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM sandtable_signups WHERE server_id=? AND week_key=?`, server, week).Scan(&count)
	return count, err
}

func (r *MySQLRepo) Signups(ctx context.Context, server int64, week int, after int64, limit int) ([]Ticket, error) {
	const query = `SELECT id,shard_number,body FROM sandtable_signups WHERE server_id=? AND week_key=? AND id>? ORDER BY id LIMIT ?`
	if limit < 1 || limit > 256 {
		return nil, ErrInvalid
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, week, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Ticket, 0, limit)
	for rows.Next() {
		var row Ticket
		var raw []byte
		if err := rows.Scan(&row.ID, &row.Shard, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &row.Signup); err != nil {
			return nil, err
		}
		row.Server = server
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *MySQLRepo) ShardSignups(ctx context.Context, server int64, week, number, shards int) ([]Ticket, error) {
	const query = `SELECT id,body FROM (
	 SELECT id,body,ROW_NUMBER() OVER (ORDER BY id)-1 AS signup_position FROM sandtable_signups WHERE server_id=? AND week_key=?
	) u WHERE MOD(signup_position,?)=? ORDER BY id LIMIT 101`
	if number <= 0 || shards < number {
		return nil, ErrInvalid
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, week, shards, number-1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Ticket, 0, SeatCount)
	for rows.Next() {
		var row Ticket
		var body []byte
		if err := rows.Scan(&row.ID, &body); err != nil {
			return nil, err
		}
		if len(result) >= SeatCount {
			return nil, ErrConflict
		}
		if err := json.Unmarshal(body, &row.Signup); err != nil {
			return nil, err
		}
		row.Server, row.Shard = server, number
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *MySQLRepo) Assign(ctx context.Context, key MapKey, ids []int64) error {
	if len(ids) < 1 || len(ids) > SeatCount {
		return ErrInvalid
	}
	const query = `UPDATE sandtable_signups SET shard_number=? WHERE server_id=? AND week_key=? AND shard_number=0 AND id IN (`
	args := make([]any, 0, len(ids)+3)
	args = append(args, key.Number, key.Server, key.Week)
	for _, id := range ids {
		args = append(args, id)
	}
	result, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query+strings.Repeat("?,", len(ids)-1)+"?)", args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return ErrConflict
	}
	return nil
}

func (r *MySQLRepo) Map(ctx context.Context, key MapKey) (*ShardState, error) {
	const query = `SELECT id,body FROM sandtable_maps WHERE server_id=? AND week_key=? AND shard_number=? FOR UPDATE`
	var id int64
	var body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, key.Server, key.Week, key.Number).Scan(&id, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	state := new(ShardState)
	if err = json.Unmarshal(body, state); err != nil {
		return nil, fmt.Errorf("decode sandtable map: %w", err)
	}
	state.ID = id
	return state, nil
}

func (r *MySQLRepo) CreateMap(ctx context.Context, state *ShardState) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	state.ID = id
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO sandtable_maps(id,server_id,week_key,shard_number,body) VALUES(?,?,?,?,?)`, id, state.Server, state.Week, state.Number, body)
	return err
}

func (r *MySQLRepo) SaveMap(ctx context.Context, state *ShardState) error {
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sandtable_maps SET settled=?,body=? WHERE id=? AND server_id=?`, state.Settled, body, state.ID, state.Server)
	return err
}

func (r *MySQLRepo) ActiveMaps(ctx context.Context, server int64, week int) ([]MapKey, error) {
	const query = `SELECT week_key,shard_number FROM sandtable_maps WHERE server_id=? AND settled=FALSE AND week_key<=? ORDER BY week_key,shard_number LIMIT 128`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, week)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MapKey
	for rows.Next() {
		row := MapKey{Server: server}
		if err := rows.Scan(&row.Week, &row.Number); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) Request(ctx context.Context, role model.Role, key string) (RequestRecord, bool, error) {
	const query = `SELECT fingerprint,body FROM sandtable_requests WHERE origin_server_id=? AND role_id=? AND request_id=?`
	var out RequestRecord
	var digest, body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&digest, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	if len(digest) != len(out.Hash) {
		return out, false, ErrConflict
	}
	copy(out.Hash[:], digest)
	if err = json.Unmarshal(body, &out.Result); err != nil {
		return out, false, err
	}
	return out, true, nil
}

func (r *MySQLRepo) SaveRequest(ctx context.Context, role model.Role, key string, receipt RequestRecord) error {
	body, err := json.Marshal(receipt.Result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	const query = `INSERT INTO sandtable_requests(id,server_id,origin_server_id,role_id,request_id,fingerprint,body) VALUES(?,?,?,?,?,?,?)`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, id, role.ServerID, role.OriginServerID, role.RoleID, key, receipt.Hash[:], body)
	return err
}
