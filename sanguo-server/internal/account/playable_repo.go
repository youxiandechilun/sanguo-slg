package account

import (
	"context"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

const maxPlayableRolePage = 1000

// PlayableRoles pages the current route by globally unique role ID. The origin
// stays attached so scheduled rewards can use the permanent role ledger key.
func (r *MySQLRepo) PlayableRoles(ctx context.Context, serverID int64, minLevel int, afterID int64, limit int) ([]model.Role, error) {
	if serverID <= 0 || minLevel < 1 || afterID < 0 || limit < 1 || limit > maxPlayableRolePage {
		return nil, ErrInvalid
	}
	const query = `SELECT player_id, origin_server_id FROM players
		WHERE server_id = ? AND player_id > ? AND level >= ? AND origin_server_id > 0
		ORDER BY player_id LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, serverID, afterID, minLevel, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Role, 0, limit)
	for rows.Next() {
		role := model.Role{ServerID: serverID}
		if err := rows.Scan(&role.RoleID, &role.OriginServerID); err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}
