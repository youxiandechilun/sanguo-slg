package liveops

import (
	"context"
	"errors"
	"fmt"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type mergeNameRow struct {
	ID, Origin, Leader, LeaderOrigin int64
	Display                          string
}

func (s *MergeService) moveNames(ctx context.Context, plan MergePlan) (roles, legions int64, err error) {
	roles, err = s.renameGroup(ctx, plan, false)
	if err != nil {
		return roles, 0, err
	}
	legions, err = s.renameGroup(ctx, plan, true)
	return roles, legions, err
}

func (s *MergeService) renameGroup(ctx context.Context, plan MergePlan, guild bool) (int64, error) {
	marks, args := mergeList(plan.Request.Sources)
	playerNames := `SELECT pid,origin,display,0,0 FROM (SELECT p.player_id AS pid,p.origin_server_id AS origin,p.nickname AS display,
	 ROW_NUMBER() OVER (PARTITION BY p.nickname_key ORDER BY g.opened_at,p.origin_server_id,p.player_id) AS keep_order
	 FROM players p JOIN game_servers g ON g.server_id=p.origin_server_id WHERE p.server_id IN ` + marks + `) ranked_names
	 WHERE keep_order>1 AND pid>? ORDER BY pid LIMIT 128`
	guildNames := `SELECT gid,origin,display,leader,leader_origin FROM (SELECT l.legion_id AS gid,COALESCE(l.origin_server_id,l.server_id) AS origin,
	 l.legion_name AS display,l.leader_id AS leader,COALESCE(p.origin_server_id,0) AS leader_origin,
	 ROW_NUMBER() OVER (PARTITION BY l.legion_name ORDER BY g.opened_at,COALESCE(l.origin_server_id,l.server_id),l.legion_id) AS keep_order
	 FROM legions l JOIN game_servers g ON g.server_id=COALESCE(l.origin_server_id,l.server_id)
	 LEFT JOIN players p ON p.player_id=l.leader_id WHERE l.server_id IN ` + marks + `) ranked_names
	 WHERE keep_order>1 AND gid>? ORDER BY gid LIMIT 128`
	query := playerNames
	if guild {
		query = guildNames
	}
	var cursor, changed int64
	for {
		rows, err := dbtx.Queryer(ctx, s.db).QueryContext(ctx, query, append(args, cursor)...)
		if err != nil {
			return changed, err
		}
		page := make([]mergeNameRow, 0, 128)
		for rows.Next() {
			var row mergeNameRow
			if err := rows.Scan(&row.ID, &row.Origin, &row.Display, &row.Leader, &row.LeaderOrigin); err != nil {
				rows.Close()
				return changed, err
			}
			page = append(page, row)
			cursor = row.ID
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return changed, err
		}
		for _, entry := range page {
			if err := s.renameEntry(ctx, plan, entry, guild); err != nil {
				return changed, err
			}
			changed++
		}
		if len(page) < 128 {
			return changed, nil
		}
	}
}

func (s *MergeService) renameEntry(ctx context.Context, plan MergePlan, row mergeNameRow, guild bool) error {
	name, key, err := s.nextMergeName(ctx, plan.Request.Sources, row, guild)
	if err != nil {
		return err
	}
	executor := dbtx.Queryer(ctx, s.db)
	role := model.Role{ServerID: plan.Request.Target, OriginServerID: row.Origin, RoleID: row.ID}
	category, subject, asset := "role", "合服改名补偿", s.rules.Items[0]
	if guild {
		category, subject, asset = "legion", "合服军团改名补偿", s.rules.Items[1]
		if row.Leader <= 0 || row.LeaderOrigin <= 0 {
			return ErrMergeReconcile
		}
		role.RoleID, role.OriginServerID = row.Leader, row.LeaderOrigin
		_, err = executor.ExecContext(ctx, `UPDATE legions SET legion_name=? WHERE legion_id=?`, name, row.ID)
	} else {
		_, err = executor.ExecContext(ctx, `UPDATE players SET nickname=?,nickname_key=? WHERE player_id=? AND origin_server_id=?`, name, key, row.ID, row.Origin)
	}
	if err != nil {
		return err
	}
	return s.mail.EnqueueMerge(ctx, role, fmt.Sprintf("merge:%d:%s:%d", plan.ID, category, row.ID), subject, []inventory.Delta{{Asset: asset, Amount: 1}})
}

func (s *MergeService) nextMergeName(ctx context.Context, servers []int64, row mergeNameRow, guild bool) (string, string, error) {
	marks, args := mergeList(servers)
	query := `SELECT EXISTS(SELECT 1 FROM players WHERE server_id IN ` + marks + ` AND nickname_key=? AND player_id<>?)`
	if guild {
		query = `SELECT EXISTS(SELECT 1 FROM legions WHERE server_id IN ` + marks + ` AND legion_name=? AND legion_id<>?)`
	}
	executor := dbtx.Queryer(ctx, s.db)
	for attempt := 0; attempt < 128; attempt++ {
		name := mergeName(row.Display, row.Origin, row.ID, attempt, 64)
		key := mergeNameKey(name)
		lookup := key
		if guild {
			lookup = name
		}
		var exists bool
		if err := executor.QueryRowContext(ctx, query, append(args, lookup, row.ID)...).Scan(&exists); err != nil {
			return "", "", err
		}
		if !exists {
			return name, key, nil
		}
	}
	return "", "", ErrMergeConflict
}
