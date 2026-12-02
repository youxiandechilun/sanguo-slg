package account

import (
	"context"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) LegionAudience(ctx context.Context, server, legion int64) ([]int64, error) {
	if server <= 0 || legion <= 0 {
		return nil, ErrInvalid
	}
	const maxAudience = 64
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT player_id FROM players WHERE server_id=? AND legion_id=? ORDER BY player_id LIMIT ?`, server, legion, maxAudience+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, 10)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > maxAudience {
		return nil, ErrUnavailable
	}
	return out, nil
}
