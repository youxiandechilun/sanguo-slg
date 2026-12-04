package growth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

// ReadProfileTitles returns only the earned ranks and titles stored by growth.
func (r *MySQLRepo) ReadProfileTitles(ctx context.Context, role model.Role) (int, []string, []string, error) {
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT global_growth FROM players
		WHERE origin_server_id=? AND player_id=? AND server_id=?`, role.OriginServerID, role.RoleID, role.ServerID).Scan(&raw)
	if err != nil || len(raw) == 0 {
		return 0, nil, nil, err
	}
	var progress Account
	if err := json.Unmarshal(raw, &progress); err != nil {
		return 0, nil, nil, err
	}
	return progress.NobilityRank, progress.Honors, progress.Titles, nil
}

// GrantProfileTitles appends earned titles and invalidates the battle snapshot in
// the same transaction as the trusted grant that earned them.
func (r *MySQLRepo) GrantProfileTitles(ctx context.Context, role model.Role, titles []string, dirty GrowthInvalidator) error {
	return dbtx.Within(ctx, r.db, func(tx context.Context) error {
		const load = `SELECT JSON_TYPE(global_growth),JSON_EXTRACT(global_growth,'$.titles') FROM players
			WHERE server_id=? AND origin_server_id=? AND player_id=? FOR UPDATE`
		executor := dbtx.Queryer(tx, r.db)
		var raw []byte
		var shape sql.NullString
		if err := executor.QueryRowContext(tx, load, role.ServerID, role.OriginServerID, role.RoleID).Scan(&shape, &raw); err != nil {
			return err
		}
		if shape.Valid && shape.String != "OBJECT" && shape.String != "NULL" {
			return fmt.Errorf("stored global growth has invalid JSON type %s", shape.String)
		}
		var earned []string
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &earned); err != nil {
				return err
			}
		}
		previous := len(earned)
		for _, title := range titles {
			if title == "" {
				return ErrOperationInvalid
			}
			if !slices.Contains(earned, title) {
				earned = append(earned, title)
			}
		}
		if len(earned) == previous {
			return nil
		}
		data, err := json.Marshal(earned)
		if err != nil {
			return err
		}
		const save = `UPDATE players SET global_growth=JSON_SET(IF(JSON_TYPE(global_growth)='OBJECT',global_growth,JSON_OBJECT()),'$.titles',CAST(? AS JSON))
			WHERE server_id=? AND origin_server_id=? AND player_id=?`
		if _, err := executor.ExecContext(tx, save, string(data), role.ServerID, role.OriginServerID, role.RoleID); err != nil {
			return err
		}
		return dirty.MarkGrowthDirty(tx, role)
	})
}
