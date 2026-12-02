package liveops

import (
	"context"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
	"strings"
)

func (r *TaskMySQLRepo) ImportTaskSubjects(ctx context.Context, role model.Role, subjects []taskSubject) ([]taskSubject, error) {
	tx := dbtx.Queryer(ctx, r.db)
	const find = `SELECT metric,subject FROM liveops_task_uniques WHERE origin_server_id=? AND role_id=?
	 AND metric IN ('first_obtain_general','first_equip_stratagem_per_general','owned_stratagems','distinct_generals_leveled','equipped_slots')`
	rows, err := tx.QueryContext(ctx, find, role.OriginServerID, role.RoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := make(map[taskSubject]struct{}, len(subjects))
	for rows.Next() {
		var row taskSubject
		if err := rows.Scan(&row.metric, &row.subject); err != nil {
			return nil, err
		}
		known[row] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	fresh := make([]taskSubject, 0, len(subjects))
	for _, row := range subjects {
		if _, seen := known[row]; !seen {
			fresh = append(fresh, row)
			known[row] = struct{}{}
		}
	}
	const chunk = 128
	const insert = `INSERT INTO liveops_task_uniques(id,server_id,origin_server_id,role_id,metric,subject) VALUES `
	for offset := 0; offset < len(fresh); offset += chunk {
		batch := fresh[offset:min(offset+chunk, len(fresh))]
		args := make([]any, 0, len(batch)*6)
		for _, row := range batch {
			id, err := r.ids.Next()
			if err != nil {
				return nil, err
			}
			args = append(args, id, role.ServerID, role.OriginServerID, role.RoleID, row.metric, row.subject)
		}
		values := strings.Repeat("(?,?,?,?,?,?),", len(batch)-1) + "(?,?,?,?,?,?)"
		if _, err := tx.ExecContext(ctx, insert+values, args...); err != nil {
			return nil, err
		}
	}
	return fresh, nil
}
