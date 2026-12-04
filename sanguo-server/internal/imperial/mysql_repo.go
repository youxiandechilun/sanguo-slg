package imperial

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo { return &MySQLRepo{db: db, ids: ids} }
func (r *MySQLRepo) Within(ctx context.Context, run func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, run)
}

func (r *MySQLRepo) Lock(ctx context.Context, server int64, key string) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO imperial_locks (server_id,lock_key) VALUES (?,?)
ON DUPLICATE KEY UPDATE lock_key=VALUES(lock_key)`, server, key)
	return err
}

func (r *MySQLRepo) Role(ctx context.Context, server, id int64) (model.Role, error) {
	var role model.Role
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT server_id,origin_server_id,player_id FROM players
WHERE server_id=? AND player_id=? AND origin_server_id IS NOT NULL`, server, id).Scan(&role.ServerID, &role.OriginServerID, &role.RoleID)
	return role, mapped(err)
}

func (r *MySQLRepo) Merged(ctx context.Context, server int64) (bool, error) {
	var yes bool
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM game_servers WHERE status=3 AND merged_into_server_id=?)`, server).Scan(&yes)
	return yes, err
}

func (r *MySQLRepo) Get(ctx context.Context, server, scope int64, key string) ([]byte, error) {
	var data []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT body_json FROM imperial_state WHERE server_id=? AND scope_id=? AND state_key=?`, server, scope, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return data, err
}

func (r *MySQLRepo) Put(ctx context.Context, server, scope int64, key string, data []byte) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO imperial_state (id,server_id,scope_id,state_key,body_json)
VALUES (?,?,?,?,?) ON DUPLICATE KEY UPDATE body_json=VALUES(body_json)`, id, server, scope, key, string(data))
	return err
}

func (r *MySQLRepo) Drop(ctx context.Context, server, scope int64, key string) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `DELETE FROM imperial_state WHERE server_id=? AND scope_id=? AND state_key=?`, server, scope, key)
	return err
}

func (r *MySQLRepo) Receipt(ctx context.Context, role model.Role, key string) ([32]byte, Result, bool, error) {
	var hash [32]byte
	var raw, data []byte
	var result Result
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint,result_json FROM imperial_commands
WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&raw, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return hash, result, false, nil
	}
	if err != nil {
		return hash, result, false, err
	}
	if len(raw) != len(hash) {
		return hash, result, false, fmt.Errorf("invalid Imperial fingerprint")
	}
	copy(hash[:], raw)
	err = json.Unmarshal(data, &result)
	return hash, result, err == nil, err
}

func (r *MySQLRepo) SaveReceipt(ctx context.Context, role model.Role, key string, hash [32]byte, result Result) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO imperial_commands (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
VALUES (?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, hash[:], string(data))
	return err
}

const legionCols = `legion_id,server_id,legion_name,leader_id,max_members,total_power`

func scanLegion(row interface{ Scan(...any) error }) (Legion, error) {
	var l Legion
	err := row.Scan(&l.ID, &l.ServerID, &l.Name, &l.Leader, &l.Capacity, &l.Power)
	return l, mapped(err)
}
func (r *MySQLRepo) Legion(ctx context.Context, server, id int64) (Legion, error) {
	return scanLegion(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT `+legionCols+` FROM legions WHERE server_id=? AND legion_id=?`, server, id))
}

func (r *MySQLRepo) Legions(ctx context.Context, server, after int64, limit int) ([]Legion, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT `+legionCols+` FROM legions WHERE server_id=? AND legion_id>? ORDER BY legion_id LIMIT ?`, server, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Legion, 0)
	for rows.Next() {
		l, err := scanLegion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) Members(ctx context.Context, l Legion, limit int) ([]Member, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT m.server_id,p.origin_server_id,m.player_id,p.nickname,m.role,p.level,p.power,m.joined_at,
COALESCE(p.last_login_at,m.joined_at) FROM legion_members m JOIN players p ON p.player_id=m.player_id AND p.server_id=m.server_id
WHERE m.server_id=? AND m.legion_id=? ORDER BY m.joined_at,m.player_id LIMIT ?`, l.ServerID, l.ID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ServerID, &m.OriginServerID, &m.RoleID, &m.Nickname, &m.Office, &m.AccountLevel, &m.Power, &m.Joined, &m.Active); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

const pendingLegionApplications = ` FROM legion_members officer
JOIN imperial_state a ON a.server_id=officer.server_id AND a.legion_application_id=officer.legion_id
JOIN players p ON p.server_id=a.server_id AND p.player_id=a.scope_id
WHERE officer.server_id=? AND officer.legion_id=? AND officer.player_id=? AND officer.role>=?
AND p.legion_id=0 AND p.origin_server_id IS NOT NULL`

func (r *MySQLRepo) Applications(ctx context.Context, l Legion, officerRoleID, after int64, limit int) ([]LegionApplication, error) {
	const query = `SELECT p.server_id,p.origin_server_id,p.player_id,p.nickname,p.level,p.power` + pendingLegionApplications +
		` AND a.scope_id>? ORDER BY a.scope_id LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, l.ServerID, l.ID, officerRoleID, deputyRole, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list legion applications: %w", err)
	}
	defer rows.Close()
	out := make([]LegionApplication, 0)
	for rows.Next() {
		var applicant LegionApplication
		if err := rows.Scan(&applicant.ServerID, &applicant.OriginServerID, &applicant.RoleID, &applicant.Nickname, &applicant.Level, &applicant.Power); err != nil {
			return nil, err
		}
		out = append(out, applicant)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) PendingApplicationCount(ctx context.Context, server, legion, officer int64) (int, error) {
	const query = `SELECT COUNT(*)` + pendingLegionApplications
	var count int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, server, legion, officer, deputyRole).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count legion applications: %w", err)
	}
	return count, nil
}

func (r *MySQLRepo) CreateLegion(ctx context.Context, l Legion) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO legions
(legion_id,server_id,legion_name,leader_id,max_members,total_power) VALUES (?,?,?,?,?,?)`, l.ID, l.ServerID, l.Name, l.Leader, l.Capacity, l.Power)
	return mapped(err)
}
func (r *MySQLRepo) UpdateLegion(ctx context.Context, l Legion) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE legions SET legion_name=?,leader_id=?,max_members=?,total_power=?
WHERE server_id=? AND legion_id=?`, l.Name, l.Leader, l.Capacity, l.Power, l.ServerID, l.ID)
	return mapped(err)
}
func (r *MySQLRepo) AddMember(ctx context.Context, l Legion, role model.Role, office int, now time.Time) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO legion_members (legion_id,player_id,server_id,role,joined_at) VALUES (?,?,?,?,?)`,
		l.ID, role.RoleID, l.ServerID, office, now.UTC())
	return mapped(err)
}
func (r *MySQLRepo) SetOffice(ctx context.Context, l Legion, id int64, office int) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE legion_members SET role=? WHERE server_id=? AND legion_id=? AND player_id=?`,
		office, l.ServerID, l.ID, id)
	return err
}
func (r *MySQLRepo) DropMember(ctx context.Context, l Legion, id int64) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `DELETE FROM legion_members WHERE server_id=? AND legion_id=? AND player_id=?`,
		l.ServerID, l.ID, id)
	return err
}
func (r *MySQLRepo) DropLegion(ctx context.Context, l Legion) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `DELETE FROM legions WHERE server_id=? AND legion_id=?`, l.ServerID, l.ID)
	return err
}

func mapped(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrConflict
	}
	return err
}
