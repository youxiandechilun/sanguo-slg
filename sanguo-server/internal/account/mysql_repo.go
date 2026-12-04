package account

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db *sql.DB
}

func NewMySQLRepo(db *sql.DB) *MySQLRepo {
	return &MySQLRepo{db: db}
}

func (r *MySQLRepo) Within(ctx context.Context, f func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, f)
}

const serverColumns = `server_id, server_name, status, COALESCE(merged_into_server_id,0), UNIX_TIMESTAMP(opened_at)`

type rowScanner interface{ Scan(...any) error }

func scanServer(row rowScanner) (Server, error) {
	var server Server
	var started int64
	err := row.Scan(&server.ID, &server.Name, &server.Status, &server.TargetID, &started)
	server.OpenedAt = time.Unix(started, 0).UTC()
	return server, missing(err)
}

func (r *MySQLRepo) Servers(ctx context.Context) ([]Server, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT `+serverColumns+` FROM game_servers ORDER BY (status = 4) DESC, server_id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := make([]Server, 0)
	for rows.Next() {
		server, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

func (r *MySQLRepo) Server(ctx context.Context, id int64) (Server, error) {
	return scanServer(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT `+serverColumns+` FROM game_servers WHERE server_id = ?`, id))
}

const cardColumns = `p.server_id, p.origin_server_id, p.player_id, p.nickname, p.avatar, p.level`

func (r *MySQLRepo) Roles(ctx context.Context, accountID string) ([]RoleCard, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT `+cardColumns+`
		FROM players p WHERE p.account_id=? AND p.origin_server_id IS NOT NULL ORDER BY p.origin_server_id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]RoleCard, 0)
	for rows.Next() {
		var role RoleCard
		if err := rows.Scan(&role.ServerID, &role.OriginServerID, &role.RoleID, &role.Nickname, &role.Avatar, &role.Level); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (r *MySQLRepo) Role(ctx context.Context, accountID string, originID int64) (RoleCard, string, error) {
	var role RoleCard
	var key string
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT `+cardColumns+`, p.nickname_key
		FROM players p WHERE p.origin_server_id=? AND p.account_id=?`, originID, accountID).
		Scan(&role.ServerID, &role.OriginServerID, &role.RoleID, &role.Nickname, &role.Avatar, &role.Level, &key)
	return role, key, missing(err)
}

func (r *MySQLRepo) CreateRole(ctx context.Context, accountID, key string, state State) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO players
		(player_id, server_id, origin_server_id, account_id, nickname, nickname_key, avatar, level, account_exp, main_stage_id, main_clears)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, state.RoleID, state.ServerID, state.OriginServerID, accountID, state.Nickname,
		key, state.Avatar, state.Level, state.Experience, state.MainClears+1, state.MainClears)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrRoleConflict
	}
	return err
}

func (r *MySQLRepo) PutSession(ctx context.Context, session Session) error {
	tx := dbtx.Queryer(ctx, r.db)
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT player_id FROM players WHERE player_id=? AND server_id=? AND origin_server_id=? FOR UPDATE`,
		session.Role.RoleID, session.Role.ServerID, session.Role.OriginServerID).Scan(&id); err != nil {
		return missing(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET last_login_at=UTC_TIMESTAMP(6) WHERE player_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO game_role_activity_days(id,server_id,origin_server_id,role_id,day_key)
		VALUES (?,?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE server_id=incoming.server_id`, session.ActivityID, session.Role.ServerID,
		session.Role.OriginServerID, session.Role.RoleID, session.Day); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO game_account_sessions
		(session_id, server_id, origin_server_id, role_id, account_id, token_digest, expires_at_seconds)
		VALUES (?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE session_id=VALUES(session_id), server_id=VALUES(server_id), origin_server_id=VALUES(origin_server_id),
			role_id=VALUES(role_id), token_digest=VALUES(token_digest), expires_at_seconds=VALUES(expires_at_seconds)`,
		session.ID, session.Role.ServerID, session.Role.OriginServerID, session.Role.RoleID, session.AccountID,
		session.Digest[:], session.ExpiresAt.Unix())
	return err
}

func (r *MySQLRepo) SessionRole(ctx context.Context, digest [32]byte, now time.Time) (model.Role, error) {
	var role model.Role
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT p.server_id,p.origin_server_id,p.player_id
		FROM game_account_sessions s
		JOIN players p ON p.player_id=s.role_id AND p.origin_server_id=s.origin_server_id AND p.account_id=s.account_id
		JOIN game_servers g ON g.server_id=p.server_id
		WHERE s.token_digest=? AND s.expires_at_seconds>? AND g.status IN (1,4)`, digest[:], now.Unix()).
		Scan(&role.ServerID, &role.OriginServerID, &role.RoleID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Role{}, ErrUnauthorized
	}
	return role, err
}

const stateQuery = `SELECT ` + cardColumns + `, p.account_exp, p.main_clears, p.vip_level, p.legion_id, p.stamina_anchor,
	p.stamina_cap_bonus, p.stamina_day, p.stamina_meals, p.stamina_buys, p.ftue_flags, p.opening_offer_shown,
	(SELECT UNIX_TIMESTAMP(g.opened_at) FROM game_servers g WHERE g.server_id=p.origin_server_id)
	FROM players p WHERE p.player_id=? AND p.server_id=? AND p.origin_server_id=?`

func scanState(row rowScanner) (State, error) {
	var state State
	var openedAt int64
	err := row.Scan(&state.ServerID, &state.OriginServerID, &state.RoleID, &state.Nickname, &state.Avatar,
		&state.Level, &state.Experience, &state.MainClears, &state.VIP, &state.LegionID, &state.StaminaAnchor,
		&state.StaminaBonus, &state.StaminaDay, &state.MealBits, &state.StaminaBuys, &state.TutorialFlags,
		&state.OfferShown, &openedAt)
	state.OpenedAt = time.Unix(openedAt, 0).UTC()
	return state, missing(err)
}

func (r *MySQLRepo) State(ctx context.Context, role model.Role) (State, error) {
	return scanState(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, stateQuery, role.RoleID, role.ServerID, role.OriginServerID))
}

func (r *MySQLRepo) LockState(ctx context.Context, role model.Role) (State, error) {
	return scanState(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, stateQuery+` FOR UPDATE`, role.RoleID, role.ServerID, role.OriginServerID))
}

func (r *MySQLRepo) SaveState(ctx context.Context, state State) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE players
		SET level=?, account_exp=?, main_stage_id=?, main_clears=?, vip_level=?, stamina_anchor=?, stamina_cap_bonus=?,
		    stamina_day=?, stamina_meals=?, stamina_buys=?, ftue_flags=?, opening_offer_shown=?
		WHERE player_id=? AND server_id=? AND origin_server_id=?`, state.Level, state.Experience, state.MainClears+1,
		state.MainClears, state.VIP, state.StaminaAnchor, state.StaminaBonus, state.StaminaDay, state.MealBits,
		state.StaminaBuys, state.TutorialFlags, state.OfferShown, state.RoleID, state.ServerID, state.OriginServerID)
	return err
}

type storedAccountCommandResult struct {
	*MutationResult
	RenamedRole *RoleCard            `json:"renamed_role,omitempty"`
	AvatarRole  *RoleCard            `json:"avatar_role,omitempty"`
	Appearance  *AppearanceSelection `json:"appearance,omitempty"`
}

func (r *MySQLRepo) Command(ctx context.Context, role model.Role, requestID string) (commandReceipt, bool, error) {
	var receipt commandReceipt
	var fingerprint, body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT command_id, fingerprint, result_json FROM game_account_commands
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, requestID).
		Scan(&receipt.ID, &fingerprint, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return commandReceipt{}, false, nil
	}
	if err != nil {
		return commandReceipt{}, false, err
	}
	copy(receipt.Fingerprint[:], fingerprint)
	persisted := storedAccountCommandResult{MutationResult: &receipt.Result}
	err = json.Unmarshal(body, &persisted)
	receipt.RenamedRole = persisted.RenamedRole
	receipt.AvatarRole = persisted.AvatarRole
	receipt.Appearance = persisted.Appearance
	return receipt, err == nil, err
}

func (r *MySQLRepo) PutCommand(ctx context.Context, role model.Role, requestID string, receipt commandReceipt) error {
	persisted := storedAccountCommandResult{RenamedRole: receipt.RenamedRole, AvatarRole: receipt.AvatarRole, Appearance: receipt.Appearance}
	if receipt.RenamedRole == nil && receipt.AvatarRole == nil && receipt.Appearance == nil {
		persisted.MutationResult = &receipt.Result
	}
	body, err := json.Marshal(persisted)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_account_commands
		(command_id, server_id, origin_server_id, role_id, request_id, fingerprint, result_json) VALUES (?,?,?,?,?,?,?)`,
		receipt.ID, role.ServerID, role.OriginServerID, role.RoleID, requestID, receipt.Fingerprint[:], body)
	return err
}

func (r *MySQLRepo) CheckPasswordSchema(ctx context.Context) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT username, account_id, password_hash, created_at FROM account_credentials LIMIT 0`)
	if err != nil {
		return err
	}
	return rows.Close()
}

func (r *MySQLRepo) CreatePasswordAccount(ctx context.Context, record PasswordAccount) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx,
		`INSERT INTO account_credentials (username, account_id, password_hash, created_at) VALUES (?,?,?,?)`,
		record.Username, record.AccountID, record.PasswordHash, record.CreatedAt.UTC())
	if err != nil {
		var myErr *mysql.MySQLError
		if errors.As(err, &myErr) && myErr.Number == 1062 {
			return ErrAccountExists
		}
		return err
	}
	return nil
}

func (r *MySQLRepo) FindPasswordAccount(ctx context.Context, username string) (PasswordAccount, error) {
	var rec PasswordAccount
	var created int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx,
		`SELECT username, account_id, password_hash, UNIX_TIMESTAMP(created_at) FROM account_credentials WHERE username = ?`,
		username).Scan(&rec.Username, &rec.AccountID, &rec.PasswordHash, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return PasswordAccount{}, ErrInvalidCredentials
	}
	if err != nil {
		return PasswordAccount{}, err
	}
	rec.CreatedAt = time.Unix(created, 0).UTC()
	return rec, nil
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
