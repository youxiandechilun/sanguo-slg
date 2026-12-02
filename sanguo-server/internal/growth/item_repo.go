package growth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

const maxGrowthItems = 64

func (r *MySQLRepo) ListBag(ctx context.Context, role model.Role, afterID int64, limit int) (GrowthItemPage, error) {
	if limit < 1 || limit >= maxGrowthItems {
		return GrowthItemPage{}, ErrOperationInvalid
	}
	page := GrowthItemPage{Items: make([]PhysicalItem, 0, limit)}
	const query = `SELECT id,body_json FROM growth_instances WHERE origin_server_id=? AND role_id=? AND owner_general_id=0 AND id>? ORDER BY id LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, afterID, limit+1)
	if err != nil {
		return page, fmt.Errorf("list growth backpack: %w", err)
	}
	defer rows.Close()
	var last int64
	for rows.Next() {
		var id int64
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return page, fmt.Errorf("scan growth backpack: %w", err)
		}
		if len(page.Items) == limit {
			page.NextAfterID = last
			break
		}
		var item PhysicalItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return page, fmt.Errorf("decode growth backpack: %w", err)
		}
		page.Items = append(page.Items, item)
		last = id
	}
	return page, rows.Err()
}

func (r *MySQLRepo) LoadItems(ctx context.Context, role model.Role, request OperationRequest) (map[string]PhysicalItem, error) {
	result := make(map[string]PhysicalItem)
	if request.GeneralID == 0 && request.TargetGeneralID == 0 && request.InstanceID == "" && request.ItemID == "" {
		return result, nil
	}
	boundGeneral := 0
	if request.ModuleID == 11 && request.Key == "exclusive" && (request.Action == "equip" || request.Action == "switch") {
		boundGeneral = request.GeneralID
	}
	const query = `SELECT instance_key,body_json,bound_general_id FROM growth_instances
	WHERE origin_server_id=? AND role_id=? AND ((owner_general_id<>0 AND owner_general_id IN (?,?)) OR instance_key IN (?,?) OR bound_general_id=?)
	ORDER BY id LIMIT 65`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, request.GeneralID, request.TargetGeneralID, request.InstanceID, request.ItemID, boundGeneral)
	if err != nil {
		return nil, fmt.Errorf("load growth instances: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var bound sql.NullInt32
		var body []byte
		if err := rows.Scan(&key, &body, &bound); err != nil {
			return nil, fmt.Errorf("read growth instance: %w", err)
		}
		var item PhysicalItem
		if err := json.Unmarshal(body, &item); err != nil {
			return nil, fmt.Errorf("decode growth instance: %w", err)
		}
		if item.ID != key || len(result) >= maxGrowthItems || bound.Valid != (item.BoundGeneralID != 0) || int(bound.Int32) != item.BoundGeneralID {
			return nil, ErrOperationConflict
		}
		result[key] = item
	}
	return result, rows.Err()
}

func (r *MySQLRepo) SaveItems(ctx context.Context, role model.Role, items map[string]PhysicalItem, loaded map[string]bool, ids GrowthIDGenerator) error {
	if len(items) > maxGrowthItems {
		return ErrOperationInvalid
	}
	var current, added []PhysicalItem
	for _, id := range sorted(items) {
		item := items[id]
		if id == "" || item.ID != id || item.Kind == "" || item.ItemID == "" {
			return ErrOperationInvalid
		}
		if err := validateItemBinding(item); err != nil {
			return err
		}
		if loaded[id] {
			current = append(current, item)
		} else {
			added = append(added, item)
		}
	}
	var removed []string
	for _, id := range sorted(loaded) {
		if _, exists := items[id]; !exists {
			removed = append(removed, id)
		}
	}
	if err := r.removeInstances(ctx, role, removed); err != nil {
		return err
	}
	if err := r.updateInstances(ctx, role, current); err != nil {
		return err
	}
	return r.insertInstances(ctx, role, added, ids)
}

func validateItemBinding(item PhysicalItem) error {
	if item.Kind == "hero_artifact" && item.ItemID == "exclusive" {
		if item.BoundGeneralID <= 0 || item.GeneralID != 0 && item.GeneralID != item.BoundGeneralID {
			return ErrOperationConflict
		}
	} else if item.BoundGeneralID != 0 {
		return ErrOperationInvalid
	}
	return nil
}

func (r *MySQLRepo) removeInstances(ctx context.Context, role model.Role, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	const query = `DELETE FROM growth_instances WHERE origin_server_id=? AND role_id=? AND instance_key IN (`
	args := make([]any, 0, len(keys)+2)
	args = append(args, role.OriginServerID, role.RoleID)
	for _, key := range keys {
		args = append(args, key)
	}
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query+strings.Repeat("?,", len(keys)-1)+"?)", args...)
	if err != nil {
		return fmt.Errorf("consume growth instances: %w", err)
	}
	return nil
}

func (r *MySQLRepo) updateInstances(ctx context.Context, role model.Role, items []PhysicalItem) error {
	if len(items) == 0 {
		return nil
	}
	data, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("encode updated growth instances: %w", err)
	}
	const query = `UPDATE growth_instances AS g
	JOIN JSON_TABLE(?, '$[*]' COLUMNS(
	 ordinal FOR ORDINALITY, instance_key VARCHAR(64) PATH '$.id', kind VARCHAR(24) PATH '$.kind', template_id VARCHAR(80) PATH '$.item_id',
	 general_id INT PATH '$.general_id', bound_general_id INT PATH '$.bound_general_id', slot_name VARCHAR(32) PATH '$.slot', item_level INT PATH '$.level'
	)) AS j ON g.instance_key=CONVERT(j.instance_key USING ascii) COLLATE ascii_bin
	SET g.server_id=?,g.kind=j.kind,g.template_id=j.template_id,g.owner_general_id=COALESCE(j.general_id,0),g.bound_general_id=j.bound_general_id,
	 g.slot=COALESCE(j.slot_name,''),g.item_level=COALESCE(j.item_level,0),g.body_json=JSON_EXTRACT(?,CONCAT('$[',j.ordinal-1,']'))
	WHERE g.origin_server_id=? AND g.role_id=?`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, string(data), role.ServerID, string(data), role.OriginServerID, role.RoleID)
	if err != nil {
		return fmt.Errorf("update growth instances: %w", err)
	}
	return nil
}

func (r *MySQLRepo) insertInstances(ctx context.Context, role model.Role, items []PhysicalItem, ids GrowthIDGenerator) error {
	if len(items) == 0 {
		return nil
	}
	const query = `INSERT INTO growth_instances (id,server_id,origin_server_id,role_id,instance_key,kind,template_id,owner_general_id,bound_general_id,slot,item_level,body_json) VALUES `
	const row = `(?,?,?,?,?,?,?,?,?,?,?,?)`
	args := make([]any, 0, len(items)*12)
	for _, item := range items {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 {
			id, err = ids.Next()
			if err != nil {
				return err
			}
		}
		data, err := json.Marshal(item)
		if err != nil {
			return fmt.Errorf("encode new growth instance: %w", err)
		}
		var bound any
		if item.BoundGeneralID > 0 {
			bound = item.BoundGeneralID
		}
		args = append(args, id, role.ServerID, role.OriginServerID, role.RoleID, item.ID, item.Kind, item.ItemID, item.GeneralID, bound, item.Slot, item.Level, string(data))
	}
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, query+strings.Repeat(row+",", len(items)-1)+row, args...)
	if err != nil {
		return fmt.Errorf("insert growth instances: %w", err)
	}
	return nil
}

func (r *MySQLRepo) Stratagems(ctx context.Context, role model.Role, instanceIDs []int64) (map[int64]PhysicalStratagem, error) {
	result := make(map[int64]PhysicalStratagem, len(instanceIDs))
	if len(instanceIDs) == 0 {
		return result, nil
	}
	if len(instanceIDs) > maxGrowthItems {
		return nil, ErrOperationInvalid
	}
	const query = `SELECT id,template_id,item_level FROM growth_instances WHERE origin_server_id=? AND role_id=? AND kind='stratagem' AND id IN (`
	args := make([]any, 0, len(instanceIDs)+2)
	args = append(args, role.OriginServerID, role.RoleID)
	for _, id := range instanceIDs {
		args = append(args, id)
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query+strings.Repeat("?,", len(instanceIDs)-1)+"?)", args...)
	if err != nil {
		return nil, fmt.Errorf("query growth stratagems: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry PhysicalStratagem
		var template string
		if err := rows.Scan(&entry.ID, &template, &entry.Level); err != nil {
			return nil, fmt.Errorf("scan growth stratagem: %w", err)
		}
		raw, ok := strings.CutPrefix(template, "stratagem_")
		cfgID, err := strconv.Atoi(raw)
		if !ok || err != nil || cfgID <= 0 || entry.Level < 1 {
			return nil, ErrOperationConflict
		}
		entry.ConfigID = cfgID
		result[entry.ID] = entry
	}
	return result, rows.Err()
}
