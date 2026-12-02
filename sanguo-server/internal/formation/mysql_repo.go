package formation

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct{ db *sql.DB }

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

func (r *MySQLRepo) Within(ctx context.Context, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, fn)
}

func (r *MySQLRepo) LockSource(ctx context.Context, role model.Role) (SnapshotSource, error) {
	var source SnapshotSource
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `
		SELECT p.growth_revision,p.level,p.vip_level,GREATEST(p.main_clears,p.main_stage_id-1),
		    (SELECT GREATEST(1,DATEDIFF(DATE_ADD(UTC_TIMESTAMP(),INTERVAL 8 HOUR),
		                  DATE_ADD(g.opened_at,INTERVAL 8 HOUR))+1) FROM game_servers g WHERE g.server_id=p.origin_server_id)
		FROM players p WHERE p.server_id=? AND p.origin_server_id=? AND p.player_id=? FOR UPDATE`,
		role.ServerID, role.OriginServerID, role.RoleID).
		Scan(&source.GrowthRevision, &source.Level, &source.VIP, &source.MainClears, &source.ServerDay)
	return source, notFound(err)
}

func (r *MySQLRepo) RoleOnServer(ctx context.Context, serverID, roleID int64) (model.Role, error) {
	role := model.Role{ServerID: serverID, RoleID: roleID}
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT origin_server_id FROM players
		WHERE server_id=? AND player_id=? AND origin_server_id IS NOT NULL`, serverID, roleID).Scan(&role.OriginServerID)
	return role, notFound(err)
}

func (r *MySQLRepo) LoadGrowth(ctx context.Context, role model.Role, source SnapshotSource) (roleState, error) {
	var state roleState
	state.source = source
	db := dbtx.Queryer(ctx, r.db)
	var raw []byte
	err := db.QueryRowContext(ctx, `SELECT global_growth FROM players
		WHERE server_id=? AND origin_server_id=? AND player_id=?`, role.ServerID, role.OriginServerID, role.RoleID).Scan(&raw)
	if err != nil {
		return state, notFound(err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &state.account); err != nil {
			return state, fmt.Errorf("load formation account: %w", err)
		}
	}
	state.account.Level, state.account.VIP, state.account.ServerDay, state.account.ClearedStage =
		source.Level, source.VIP, source.ServerDay, source.MainClears
	state.account.OwnedStars = make(map[int]int)
	if state.account.PeakAwakening == nil {
		state.account.PeakAwakening = make(map[int]int)
	}
	state.heroes = make(map[int64]growth.Hero)
	rows, err := db.QueryContext(ctx, `SELECT id,general_cfg_id,star,level,break_tier,cultivation,passive_lv,ult_lv,stratagem_id,growth_json
		FROM player_generals WHERE server_id=? AND player_id=? ORDER BY id`, role.ServerID, role.RoleID)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var gid, stars, level, divine, awake, passive, ultimate, strat int
		raw = nil
		if err := rows.Scan(&id, &gid, &stars, &level, &divine, &awake, &passive, &ultimate, &strat, &raw); err != nil {
			return state, err
		}
		var hero growth.Hero
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &hero); err != nil {
				return state, fmt.Errorf("load formation general %d: %w", gid, err)
			}
		}
		hero.UnitID = "g" + strconv.FormatInt(id, 10)
		hero.GeneralID, hero.Stars, hero.Level = gid, stars, level
		hero.Divine, hero.Awakening, hero.PassiveLevel, hero.UltimateLevel, hero.StratagemID = divine, awake, passive, ultimate, strat
		state.account.OwnedStars[gid] = stars
		state.account.PeakAwakening[gid] = max(state.account.PeakAwakening[gid], awake)
		state.heroes[id] = hero
	}
	return state, rows.Err()
}

func (r *MySQLRepo) Owned(ctx context.Context, role model.Role, limit int) ([]OwnedGeneral, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT id,general_cfg_id,star FROM player_generals
		WHERE server_id=? AND player_id=? ORDER BY general_cfg_id LIMIT ?`, role.ServerID, role.RoleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OwnedGeneral, 0)
	for rows.Next() {
		var hero OwnedGeneral
		if err := rows.Scan(&hero.InstanceID, &hero.GeneralID, &hero.Stars); err != nil {
			return nil, err
		}
		out = append(out, hero)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(...any) error }

func readPreset(row scanner) (Preset, error) {
	var preset Preset
	var raw []byte
	if err := row.Scan(&preset.Mode, &preset.Version, &raw); err != nil {
		return preset, notFound(err)
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return preset, fmt.Errorf("empty stored formation")
	}
	if raw[0] == '[' || !bytes.Contains(raw, []byte(`"squads"`)) {
		legacy, err := decodeLineup(raw)
		if err != nil {
			return preset, err
		}
		preset.legacy = &legacy
		return preset, nil
	}
	if err := json.Unmarshal(raw, &preset.Draft); err != nil {
		return preset, err
	}
	return preset, nil
}

func (r *MySQLRepo) Presets(ctx context.Context, role model.Role) ([]Preset, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT mode,revision,slots_json FROM player_formations WHERE server_id=? AND player_id=?`,
		role.ServerID, role.RoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var presets []Preset
	for rows.Next() {
		preset, err := readPreset(rows)
		if err != nil {
			return nil, err
		}
		presets = append(presets, preset)
	}
	return presets, rows.Err()
}

func (r *MySQLRepo) Preset(ctx context.Context, role model.Role, mode Mode) (Preset, error) {
	return readPreset(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT mode,revision,slots_json FROM player_formations
		WHERE server_id=? AND player_id=? AND mode=?`, role.ServerID, role.RoleID, mode))
}

func (r *MySQLRepo) PutPreset(ctx context.Context, role model.Role, preset Preset) error {
	raw, err := json.Marshal(preset.Draft)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO player_formations (id,server_id,player_id,mode,revision,slots_json) VALUES(?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE revision=VALUES(revision),slots_json=VALUES(slots_json)`,
		preset.Version, role.ServerID, role.RoleID, preset.Mode, preset.Version, raw)
	return err
}

func (r *MySQLRepo) Defense(ctx context.Context, role model.Role, mode Mode) (defense, error) {
	var d defense
	var draft, snapshot []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT draft_json,snapshot_json FROM formation_defenses
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND mode=?`, role.ServerID, role.OriginServerID, role.RoleID, mode).
		Scan(&draft, &snapshot)
	if err != nil {
		return d, notFound(err)
	}
	if err := json.Unmarshal(draft, &d.Preset); err != nil {
		return d, err
	}
	return d, json.Unmarshal(snapshot, &d.Snapshot)
}

func (r *MySQLRepo) PutDefense(ctx context.Context, role model.Role, d defense) error {
	draft, err := json.Marshal(d.Preset)
	if err != nil {
		return err
	}
	snapshot, err := json.Marshal(d.Snapshot)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO formation_defenses (id,server_id,origin_server_id,role_id,mode,draft_json,snapshot_json)
		VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE server_id=VALUES(server_id),draft_json=VALUES(draft_json),snapshot_json=VALUES(snapshot_json)`,
		d.Snapshot.ID, role.ServerID, role.OriginServerID, role.RoleID, d.Preset.Mode, draft, snapshot)
	return err
}

func (r *MySQLRepo) Command(ctx context.Context, role model.Role, key string) (receipt, bool, error) {
	var out receipt
	var fingerprint, body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,fingerprint,result_json FROM formation_commands
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).
		Scan(&out.ID, &fingerprint, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	copy(out.Fingerprint[:], fingerprint)
	err = json.Unmarshal(body, &out.Result)
	return out, err == nil, err
}

func (r *MySQLRepo) PutCommand(ctx context.Context, role model.Role, key string, result receipt) error {
	raw, err := json.Marshal(result.Result)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO formation_commands (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
		VALUES(?,?,?,?,?,?,?)`, result.ID, role.ServerID, role.OriginServerID, role.RoleID, key, result.Fingerprint[:], raw)
	return err
}

func (r *MySQLRepo) MarkGrowthDirty(ctx context.Context, role model.Role, revision int64) error {
	result, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE players SET growth_revision=?
		WHERE server_id=? AND origin_server_id=? AND player_id=?`, revision, role.ServerID, role.OriginServerID, role.RoleID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrNotFound
	}
	return err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
