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

type LegacyEquipmentSalvage struct {
	repo  *MySQLRepo
	rules *OperationRules
}

func NewLegacyEquipmentSalvage(repo *MySQLRepo, rules *OperationRules) *LegacyEquipmentSalvage {
	return &LegacyEquipmentSalvage{repo: repo, rules: rules}
}

// LockLegacyEquipmentForSalvage runs after Inventory locks the player row in the same transaction.
func (s *LegacyEquipmentSalvage) LockLegacyEquipmentForSalvage(ctx context.Context, role model.Role, instanceID string) (string, []inventory.LegacyEquipmentPayment, error) {
	item, err := s.findDetachedEquipment(ctx, role, instanceID)
	if err != nil {
		return "", nil, err
	}
	entry := s.rules.items[item.ItemID]
	if entry.Kind != "equipment" || entry.Slot == "" || entry.Tier != item.Piece.Quality {
		return "", nil, inventory.ErrLegacyEquipmentUnverified
	}
	meta, err := s.repo.LoadMeta(ctx, role)
	if err != nil {
		return "", nil, err
	}
	if len(meta.PendingAffixes[item.ID]) != 0 {
		return "", nil, inventory.ErrLegacyEquipmentEquipped
	}
	receipts, err := s.equipmentReceipts(ctx, role, item.ID, entry.Slot)
	if err != nil {
		return "", nil, err
	}
	payments, err := s.rules.legacyEquipmentPayments(item, entry.Slot, receipts, meta.Ranks[idKey(9, item.ID)])
	if err != nil {
		return "", nil, err
	}
	return item.ItemID, payments, nil
}

func (s *LegacyEquipmentSalvage) findDetachedEquipment(ctx context.Context, role model.Role, instanceID string) (PhysicalItem, error) {
	var item PhysicalItem
	id, err := strconv.ParseInt(instanceID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != instanceID {
		return item, inventory.ErrNotFound
	}
	const query = `SELECT kind,template_id,owner_general_id,bound_general_id,slot,body_json FROM growth_instances
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND id=? AND instance_key=? FOR UPDATE`
	db := dbtx.Queryer(ctx, s.repo.db)
	var kind, template, slot string
	var owner int
	var bound sql.NullInt64
	var raw []byte
	err = db.QueryRowContext(ctx, query, role.ServerID, role.OriginServerID, role.RoleID, id, instanceID).
		Scan(&kind, &template, &owner, &bound, &slot, &raw)
	if errors.Is(err, sql.ErrNoRows) || err == nil && kind != "equipment" {
		return item, inventory.ErrNotFound
	}
	if err != nil {
		return item, fmt.Errorf("lock legacy equipment instance: %w", err)
	}
	if owner != 0 || bound.Valid || slot != "" {
		return item, inventory.ErrLegacyEquipmentEquipped
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return item, fmt.Errorf("decode legacy equipment instance: %w", err)
	}
	if item.ID != instanceID || item.Piece.InstanceID != instanceID || item.Kind != kind || item.ItemID != template ||
		item.GeneralID != 0 || item.BoundGeneralID != 0 || item.Slot != "" {
		return item, inventory.ErrLegacyEquipmentUnverified
	}
	const equipped = `SELECT EXISTS(SELECT 1 FROM player_generals
		WHERE server_id=? AND player_id=? AND JSON_SEARCH(growth_json,'one',?,NULL,'$.equipment.*.instance_id') IS NOT NULL)`
	var attached bool
	if err := db.QueryRowContext(ctx, equipped, role.ServerID, role.RoleID, instanceID).Scan(&attached); err != nil {
		return item, fmt.Errorf("check legacy equipment wearer: %w", err)
	}
	if attached {
		return item, inventory.ErrLegacyEquipmentEquipped
	}
	return item, nil
}

func (s *LegacyEquipmentSalvage) equipmentReceipts(ctx context.Context, role model.Role, instanceID, slot string) ([]growthReceipt, error) {
	const query = `SELECT request_id,request_hash,result_json FROM growth_operation_receipts
		WHERE origin_server_id=? AND role_id=? AND JSON_UNQUOTE(JSON_EXTRACT(result_json,?))=? ORDER BY id`
	path := `$.hero.equipment.` + strconv.Quote(slot) + `.instance_id`
	rows, err := dbtx.Queryer(ctx, s.repo.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, path, instanceID)
	if err != nil {
		return nil, fmt.Errorf("list legacy equipment receipts: %w", err)
	}
	defer rows.Close()
	var receipts []growthReceipt
	for rows.Next() {
		var key string
		var hash, body []byte
		if err := rows.Scan(&key, &hash, &body); err != nil {
			return nil, fmt.Errorf("scan legacy equipment receipt: %w", err)
		}
		var receipt growthReceipt
		if len(hash) != len(receipt.Hash) {
			return nil, inventory.ErrLegacyEquipmentUnverified
		}
		copy(receipt.Hash[:], hash)
		if err := json.Unmarshal(body, &receipt.Result); err != nil {
			return nil, fmt.Errorf("decode legacy equipment receipt: %w", err)
		}
		if receipt.Result.RequestID != key || receipt.Result.Hero == nil || receipt.Result.Hero.Equipment[slot].InstanceID != instanceID {
			return nil, inventory.ErrLegacyEquipmentUnverified
		}
		receipts = append(receipts, receipt)
	}
	return receipts, rows.Err()
}

func (s *LegacyEquipmentSalvage) DeleteLegacyEquipmentForSalvage(ctx context.Context, role model.Role, instanceID string) error {
	const remove = `DELETE FROM growth_instances WHERE server_id=? AND origin_server_id=? AND role_id=? AND instance_key=?
		AND kind='equipment' AND owner_general_id=0 AND bound_general_id IS NULL AND slot=''`
	db := dbtx.Queryer(ctx, s.repo.db)
	deleted, err := db.ExecContext(ctx, remove, role.ServerID, role.OriginServerID, role.RoleID, instanceID)
	if err != nil {
		return fmt.Errorf("delete salvaged legacy equipment: %w", err)
	}
	count, err := deleted.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return inventory.ErrConflict
	}
	const clear = `UPDATE growth_role_state SET body_json=JSON_REMOVE(body_json,?) WHERE origin_server_id=? AND role_id=?`
	path := `$.ranks.` + strconv.Quote(idKey(9, instanceID))
	if _, err := db.ExecContext(ctx, clear, path, role.OriginServerID, role.RoleID); err != nil {
		return fmt.Errorf("clear salvaged equipment wash state: %w", err)
	}
	return nil
}
