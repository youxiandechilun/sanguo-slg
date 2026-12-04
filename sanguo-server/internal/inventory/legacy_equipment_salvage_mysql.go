package inventory

import (
	"context"
	"encoding/json"
	"fmt"

	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) FindEquipmentSalvageResult(ctx context.Context, role Role, key string) (EquipmentSalvageResult, error) {
	const query = `SELECT result_json FROM inventory_equipment_salvage_receipts WHERE origin_server_id=? AND player_id=? AND request_id=?`
	var result EquipmentSalvageResult
	var raw []byte
	if err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, key).Scan(&raw); err != nil {
		return result, fmt.Errorf("inventory: read equipment salvage result: %w", err)
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return result, fmt.Errorf("inventory: decode equipment salvage result: %w", err)
	}
	return result, nil
}

func (r *MySQLRepo) SaveEquipmentSalvageResult(ctx context.Context, role Role, key string, result EquipmentSalvageResult, verified []string) error {
	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("inventory: encode equipment salvage result: %w", err)
	}
	proof, err := json.Marshal(verified)
	if err != nil {
		return fmt.Errorf("inventory: encode equipment salvage proof: %w", err)
	}
	const query = `INSERT INTO inventory_equipment_salvage_receipts
		(origin_server_id,player_id,request_id,instance_key,result_json,verified_debits_json) VALUES(?,?,?,?,?,?)`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, role.OriginServerID, role.RoleID, key, result.InstanceID, data, proof)
	if err != nil {
		return fmt.Errorf("inventory: save equipment salvage result: %w", err)
	}
	return nil
}

func (r *MySQLRepo) VerifyLegacyEquipmentPayment(ctx context.Context, role Role, payment LegacyEquipmentPayment) error {
	if !validKey(payment.RequestID, maxRequestID) || (payment.Reason != "growth.upgrade" && payment.Reason != "growth.wash") {
		return ErrLegacyEquipmentUnverified
	}
	signature, err := fingerprint(payment.Reason, payment.Debits)
	if err != nil {
		return err
	}
	stored, exists, err := r.FindReceipt(ctx, role, payment.RequestID)
	if err != nil {
		return err
	}
	if !exists || signature != stored {
		return ErrLegacyEquipmentUnverified
	}
	// Old equipment spends follow the immutable player/origin identity when a realm is merged.
	const query = `SELECT currency_type,delta,balance_scope,reason FROM currency_ledger
		WHERE origin_server_id=? AND player_id=? AND request_id=? ORDER BY line_no`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, payment.RequestID)
	if err != nil {
		return fmt.Errorf("inventory: load equipment investment ledger: %w", err)
	}
	defer rows.Close()
	index := 0
	for rows.Next() {
		var movement Delta
		var scope, storedReason string
		if err := rows.Scan(&movement.Asset, &movement.Amount, &scope, &storedReason); err != nil {
			return fmt.Errorf("inventory: read equipment investment ledger: %w", err)
		}
		if index >= len(payment.Debits) || movement != payment.Debits[index] || scope != scopeWallet || storedReason != payment.Reason {
			return ErrLegacyEquipmentUnverified
		}
		index++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("inventory: iterate equipment investment ledger: %w", err)
	}
	if index != len(payment.Debits) {
		return ErrLegacyEquipmentUnverified
	}
	return nil
}
