package growth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct{ db *sql.DB }

func NewMySQLRepo(db *sql.DB) *MySQLRepo { return &MySQLRepo{db: db} }

func (r *MySQLRepo) OwnedLevelsBelow(ctx context.Context, role model.Role, maximum int) ([]OwnedHeroLevel, error) {
	const query = `SELECT g.general_cfg_id,g.level FROM player_generals g
	JOIN players p ON p.player_id=g.player_id AND p.server_id=g.server_id
	WHERE p.player_id=? AND p.server_id=? AND p.origin_server_id=? AND g.level<?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.RoleID, role.ServerID, role.OriginServerID, maximum)
	if err != nil {
		return nil, fmt.Errorf("read owned hero levels: %w", err)
	}
	defer rows.Close()
	var out []OwnedHeroLevel
	for rows.Next() {
		var item OwnedHeroLevel
		if err := rows.Scan(&item.GeneralID, &item.Level); err != nil {
			return nil, fmt.Errorf("scan owned hero level: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) Transact(ctx context.Context, role model.Role, work func(context.Context, roleState) error) error {
	if role.RoleID <= 0 || role.ServerID <= 0 || role.OriginServerID <= 0 {
		return ErrGrowthOwner
	}
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		executor := dbtx.Queryer(ctx, r.db)
		const lock = `SELECT global_growth, level, vip_level, main_clears FROM players
		WHERE player_id=? AND server_id=? AND origin_server_id=? FOR UPDATE`
		var owner roleState
		var raw []byte
		var level, vip, stages int
		err := executor.QueryRowContext(ctx, lock, role.RoleID, role.ServerID, role.OriginServerID).Scan(&raw, &level, &vip, &stages)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGrowthOwner
		}
		if err != nil {
			return fmt.Errorf("lock growth owner: %w", err)
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &owner.Account); err != nil {
				return fmt.Errorf("decode account growth: %w", err)
			}
		}
		owner.Account.Level, owner.Account.VIP, owner.Account.ClearedStage = level, vip, stages
		if err := executor.QueryRowContext(ctx, `SELECT opened_at FROM game_servers WHERE server_id=?`, role.OriginServerID).Scan(&owner.OpenedAt); err != nil {
			return fmt.Errorf("load origin opening date: %w", err)
		}
		return work(ctx, owner)
	})
}

func (r *MySQLRepo) LoadMeta(ctx context.Context, role model.Role) (growthMeta, error) {
	const query = `SELECT id,state_version,body_json FROM growth_role_state WHERE origin_server_id=? AND role_id=?`
	var state growthMeta
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID).Scan(&state.ID, &state.Version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return state, fmt.Errorf("load growth state: %w", err)
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return growthMeta{}, fmt.Errorf("decode growth state: %w", err)
	}
	return state, nil
}

func (r *MySQLRepo) SaveMeta(ctx context.Context, role model.Role, meta growthMeta, first bool) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("encode growth state: %w", err)
	}
	executor := dbtx.Queryer(ctx, r.db)
	if first {
		const query = `INSERT INTO growth_role_state (id,server_id,origin_server_id,role_id,state_version,body_json) VALUES (?,?,?,?,?,?)`
		_, err = executor.ExecContext(ctx, query, meta.ID, role.ServerID, role.OriginServerID, role.RoleID, meta.Version, string(data))
		return err
	}
	const query = `UPDATE growth_role_state SET server_id=?,state_version=?,body_json=? WHERE id=? AND origin_server_id=? AND role_id=? AND state_version=?`
	changed, err := executor.ExecContext(ctx, query, role.ServerID, meta.Version, string(data), meta.ID, role.OriginServerID, role.RoleID, meta.Version-1)
	if err != nil {
		return fmt.Errorf("update growth state: %w", err)
	}
	rows, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrGrowthVersion
	}
	return nil
}

func (r *MySQLRepo) LoadHeroes(ctx context.Context, role model.Role, first, second int) (hero, other *Hero, err error) {
	if first == 0 && second == 0 {
		return nil, nil, nil
	}
	const query = `SELECT id,general_cfg_id,level,star,break_tier,cultivation,passive_lv,ult_lv,stratagem_id,growth_json
	FROM player_generals WHERE player_id=? AND general_cfg_id IN (?,?)`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.RoleID, first, second)
	if err != nil {
		return nil, nil, fmt.Errorf("query growth heroes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var gid, level, star, divine, awakening, passive, ultimate, stratagem int
		var raw []byte
		if err := rows.Scan(&id, &gid, &level, &star, &divine, &awakening, &passive, &ultimate, &stratagem, &raw); err != nil {
			return nil, nil, fmt.Errorf("scan growth hero: %w", err)
		}
		var parsed Hero
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, nil, fmt.Errorf("decode growth hero: %w", err)
			}
		}
		parsed.UnitID = "g" + strconv.FormatInt(id, 10)
		parsed.GeneralID, parsed.Level, parsed.Stars = gid, level, star
		parsed.Divine, parsed.Awakening, parsed.PassiveLevel, parsed.UltimateLevel, parsed.StratagemID = divine, awakening, passive, ultimate, stratagem
		if gid == first {
			hero = &parsed
		} else {
			other = &parsed
		}
	}
	return hero, other, rows.Err()
}

func (r *MySQLRepo) LoadCollection(ctx context.Context, role model.Role, account *Account) error {
	const query = `SELECT general_cfg_id,star,cultivation FROM player_generals WHERE player_id=? ORDER BY general_cfg_id`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.RoleID)
	if err != nil {
		return fmt.Errorf("query growth collection: %w", err)
	}
	defer rows.Close()
	account.OwnedStars = make(map[int]int)
	account.PeakAwakening = growMap(account.PeakAwakening)
	for rows.Next() {
		var id, star, awake int
		if err := rows.Scan(&id, &star, &awake); err != nil {
			return fmt.Errorf("read growth collection: %w", err)
		}
		account.OwnedStars[id] = star
		account.PeakAwakening[id] = max(account.PeakAwakening[id], awake)
	}
	return rows.Err()
}

func (r *MySQLRepo) SaveAccount(ctx context.Context, role model.Role, account Account) error {
	data, err := json.Marshal(account)
	if err != nil {
		return fmt.Errorf("encode lord growth: %w", err)
	}
	const query = `UPDATE players SET global_growth=? WHERE player_id=? AND origin_server_id=? AND server_id=?`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, string(data), role.RoleID, role.OriginServerID, role.ServerID)
	if err != nil {
		return fmt.Errorf("save lord growth: %w", err)
	}
	return nil
}

func (r *MySQLRepo) SaveHero(ctx context.Context, role model.Role, hero Hero) error {
	data, err := json.Marshal(hero)
	if err != nil {
		return fmt.Errorf("encode hero growth: %w", err)
	}
	const query = `UPDATE player_generals SET server_id=?,level=?,star=?,break_tier=?,cultivation=?,passive_lv=?,ult_lv=?,stratagem_id=?,growth_json=?
	WHERE player_id=? AND general_cfg_id=?`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, role.ServerID, hero.Level, hero.Stars, hero.Divine, hero.Awakening, hero.PassiveLevel, hero.UltimateLevel, hero.StratagemID, string(data), role.RoleID, hero.GeneralID)
	if err != nil {
		return fmt.Errorf("save hero growth: %w", err)
	}
	return nil
}

func (r *MySQLRepo) FindReceipt(ctx context.Context, role model.Role, key string) (growthReceipt, bool, error) {
	const query = `SELECT id,request_hash,result_json FROM growth_operation_receipts WHERE origin_server_id=? AND role_id=? AND request_id=?`
	var receipt growthReceipt
	var hash, body []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&receipt.ID, &hash, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return receipt, false, nil
	}
	if err != nil {
		return receipt, false, fmt.Errorf("read growth receipt: %w", err)
	}
	if len(hash) != len(receipt.Hash) {
		return receipt, false, fmt.Errorf("invalid growth receipt hash length")
	}
	copy(receipt.Hash[:], hash)
	if err := json.Unmarshal(body, &receipt.Result); err != nil {
		return growthReceipt{}, false, fmt.Errorf("decode growth receipt: %w", err)
	}
	return receipt, true, nil
}

func (r *MySQLRepo) SaveReceipt(ctx context.Context, role model.Role, key string, receipt growthReceipt) error {
	data, err := json.Marshal(struct {
		OperationResult
		Upgrade *growthUpgradeFact `json:"bi_upgrade,omitempty"`
	}{receipt.Result, receipt.Upgrade})
	if err != nil {
		return fmt.Errorf("encode growth receipt: %w", err)
	}
	const query = `INSERT INTO growth_operation_receipts (id,server_id,origin_server_id,role_id,request_id,request_hash,result_json) VALUES (?,?,?,?,?,?,?)`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, receipt.ID, role.ServerID, role.OriginServerID, role.RoleID, key, receipt.Hash[:], string(data))
	if err != nil {
		return fmt.Errorf("save growth receipt: %w", err)
	}
	return nil
}

func (r *MySQLRepo) RecordSpend(ctx context.Context, role model.Role, spendID int64, generalID int, amounts []inventory.Delta) error {
	debits := make([]inventory.Delta, 0, len(amounts))
	for _, amount := range amounts {
		if amount.Amount < 0 {
			debits = append(debits, amount)
		}
	}
	if len(debits) == 0 {
		return nil
	}
	data, err := json.Marshal(debits)
	if err != nil {
		return fmt.Errorf("encode growth spend: %w", err)
	}
	const query = `INSERT INTO growth_refundable_spends (id,server_id,origin_server_id,role_id,general_id,debit_json) VALUES (?,?,?,?,?,?)`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, spendID, role.ServerID, role.OriginServerID, role.RoleID, generalID, string(data))
	if err != nil {
		return fmt.Errorf("record growth spend: %w", err)
	}
	return nil
}

func (r *MySQLRepo) Refundable(ctx context.Context, role model.Role, generalID int) ([]inventory.Delta, error) {
	const query = `SELECT d.asset, -SUM(d.quantity)
	FROM growth_refundable_spends s
	CROSS JOIN JSON_TABLE(s.debit_json,'$[*]' COLUMNS(asset VARCHAR(80) PATH '$.item_id',quantity BIGINT PATH '$.quantity')) AS d
	WHERE s.origin_server_id=? AND s.role_id=? AND s.general_id=? AND s.refund_id IS NULL
	GROUP BY d.asset ORDER BY d.asset`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, generalID)
	if err != nil {
		return nil, fmt.Errorf("read refundable growth spends: %w", err)
	}
	defer rows.Close()
	var result []inventory.Delta
	for rows.Next() {
		var item inventory.Delta
		if err := rows.Scan(&item.Asset, &item.Amount); err != nil {
			return nil, fmt.Errorf("read refundable asset: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *MySQLRepo) CloseSpends(ctx context.Context, role model.Role, generalID int, resetID int64) error {
	const query = `UPDATE growth_refundable_spends SET server_id=?,refund_id=? WHERE origin_server_id=? AND role_id=? AND general_id=? AND refund_id IS NULL`
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, role.ServerID, resetID, role.OriginServerID, role.RoleID, generalID)
	if err != nil {
		return fmt.Errorf("close growth spends: %w", err)
	}
	return nil
}

func (r *MySQLRepo) TransferSpends(ctx context.Context, role model.Role, source, target int) error {
	const query = `UPDATE growth_refundable_spends SET server_id=?,general_id=? WHERE origin_server_id=? AND role_id=? AND general_id=? AND refund_id IS NULL`
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, role.ServerID, target, role.OriginServerID, role.RoleID, source)
	if err != nil {
		return fmt.Errorf("transfer growth spends: %w", err)
	}
	return nil
}
