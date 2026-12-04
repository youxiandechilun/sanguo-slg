package liveops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
	"strings"
	"time"
)

const playerArchiveColumns = `player_id,server_id,origin_server_id,account_id,nickname,nickname_key,avatar,level,account_exp,power,dragon_jade,gold,copper,sheji_coins,legion_id,main_stage_id,adv_pity_cnt,global_growth,created_at,updated_at,main_clears,vip_level,stamina_anchor,stamina_cap_bonus,stamina_day,stamina_meals,stamina_buys,ftue_flags,opening_offer_shown,sandtable_merit,imperial_seal,stamina,growth_revision,last_login_at`
const arenaArchiveColumns = `id,server_id,origin_server_id,role_id,seat_rank,best_rank,revision,attempt_day,used_attempts,next_refresh_ms`

func qualifyMergeColumns(alias, columns string) string {
	return alias + "." + strings.ReplaceAll(columns, ",", ","+alias+".")
}

func (s *MergeService) archive(ctx context.Context, plan MergePlan, at time.Time) (int64, error) {
	executor := dbtx.Queryer(ctx, s.db)
	cutoff := at.AddDate(0, 0, -s.rules.Archive.OfflineDays).UTC()
	query := `INSERT INTO merge_cold_players (` + playerArchiveColumns + `,archived_batch_id,archived_at)
	SELECT ` + qualifyMergeColumns("p", playerArchiveColumns) + `,?,? FROM players p JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=p.player_id
	WHERE p.server_id=? AND COALESCE(p.last_login_at,p.created_at)<=? AND p.level<=? AND p.legion_id=0
	AND NOT EXISTS(SELECT 1 FROM legion_members m WHERE m.player_id=p.player_id)
	AND NOT EXISTS(SELECT 1 FROM commercial_orders o WHERE o.origin_server_id=p.origin_server_id AND o.role_id=p.player_id AND o.paid_fen>0)
	AND NOT EXISTS(SELECT 1 FROM currency_ledger l WHERE l.origin_server_id=p.origin_server_id AND l.player_id=p.player_id AND l.reason='iap' AND l.delta>0)`
	result, err := executor.ExecContext(ctx, query, plan.ID, at.UTC(), plan.ID, plan.Request.Target, cutoff, s.rules.Archive.Level)
	if err != nil {
		return 0, err
	}
	archived, err := result.RowsAffected()
	if err != nil || archived == 0 {
		return archived, err
	}
	query = `INSERT INTO merge_cold_arena (` + arenaArchiveColumns + `,archived_batch_id)
	SELECT ` + qualifyMergeColumns("a", arenaArchiveColumns) + `,c.archived_batch_id FROM arena_seats a JOIN merge_cold_players c ON c.origin_server_id=a.origin_server_id AND c.player_id=a.role_id
	WHERE c.archived_batch_id=?`
	if _, err := executor.ExecContext(ctx, query, plan.ID); err != nil {
		return 0, err
	}
	const removeSeats = `DELETE a FROM arena_seats a JOIN merge_cold_arena c ON c.id=a.id WHERE c.archived_batch_id=?`
	if _, err := executor.ExecContext(ctx, removeSeats, plan.ID); err != nil {
		return 0, err
	}
	const removePlayers = `DELETE p FROM players p JOIN merge_cold_players c ON c.player_id=p.player_id AND c.origin_server_id=p.origin_server_id WHERE c.archived_batch_id=?`
	result, err = executor.ExecContext(ctx, removePlayers, plan.ID)
	if err != nil {
		return 0, err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if removed != archived {
		return 0, ErrMergeReconcile
	}
	return archived, nil
}

// RestoreIfArchived is called only after the upstream channel proves account ownership.
func (s *MergeService) RestoreIfArchived(ctx context.Context, accountID string, originID int64) error {
	if accountID == "" || originID <= 0 {
		return ErrMergeInvalid
	}
	return dbtx.Within(ctx, s.db, func(tx context.Context) error {
		executor := dbtx.Queryer(tx, s.db)
		var server int64
		query := `SELECT server_id FROM merge_cold_players WHERE account_id=? AND origin_server_id=?`
		err := executor.QueryRowContext(tx, query, accountID, originID).Scan(&server)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var status int
		if err := executor.QueryRowContext(tx, `SELECT status FROM game_servers WHERE server_id=? FOR UPDATE`, server).Scan(&status); err != nil {
			return err
		}
		if status != 1 && status != 4 {
			return ErrMergeConflict
		}
		var id, event, storedRoute int64
		var display string
		var existingKey sql.NullString
		query = `SELECT player_id,server_id,nickname,nickname_key,archived_batch_id FROM merge_cold_players WHERE account_id=? AND origin_server_id=? FOR UPDATE`
		err = executor.QueryRowContext(tx, query, accountID, originID).Scan(&id, &storedRoute, &display, &existingKey, &event)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if storedRoute != server {
			return ErrMergeConflict
		}
		key := mergeNameKey(display)
		if existingKey.Valid {
			key = existingKey.String
		}
		var collision bool
		const taken = `SELECT EXISTS(SELECT 1 FROM players WHERE server_id=? AND nickname_key=? AND player_id<>?)`
		if err := executor.QueryRowContext(tx, taken, server, key, id).Scan(&collision); err != nil {
			return err
		}
		if collision {
			name, newKey, err := s.nextMergeName(tx, []int64{server}, mergeNameRow{ID: id, Origin: originID, Display: display}, false)
			if err != nil {
				return err
			}
			const rename = `UPDATE merge_cold_players SET nickname=?,nickname_key=? WHERE player_id=?`
			if _, err := executor.ExecContext(tx, rename, name, newKey, id); err != nil {
				return err
			}
		}
		query = `INSERT INTO players (` + playerArchiveColumns + `) SELECT ` + playerArchiveColumns + ` FROM merge_cold_players WHERE player_id=? AND origin_server_id=?`
		if _, err := executor.ExecContext(tx, query, id, originID); err != nil {
			return err
		}
		role := model.Role{ServerID: server, OriginServerID: originID, RoleID: id}
		if err := s.restoreArena(tx, role); err != nil {
			return err
		}
		if collision {
			if s.mail == nil {
				return ErrMergeInvalid
			}
			key := fmt.Sprintf("merge:%d:restore-name:%d", event, id)
			if err := s.mail.EnqueueMerge(tx, role, key, "冷档恢复改名补偿", []inventory.Delta{{Asset: s.rules.Items[0], Amount: 1}}); err != nil {
				return err
			}
		}
		_, err = executor.ExecContext(tx, `DELETE FROM merge_cold_players WHERE player_id=? AND origin_server_id=?`, id, originID)
		return err
	})
}

func (s *MergeService) restoreArena(ctx context.Context, role model.Role) error {
	executor := dbtx.Queryer(ctx, s.db)
	var seat int64
	err := executor.QueryRowContext(ctx, `SELECT id FROM merge_cold_arena WHERE origin_server_id=? AND role_id=? FOR UPDATE`, role.OriginServerID, role.RoleID).Scan(&seat)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var rank int
	if err := executor.QueryRowContext(ctx, `SELECT tail_rank FROM arena_ladders WHERE server_id=? FOR UPDATE`, role.ServerID).Scan(&rank); err != nil {
		return err
	}
	rank++
	const query = `INSERT INTO arena_seats (id,server_id,origin_server_id,role_id,seat_rank,best_rank,revision,attempt_day,used_attempts,next_refresh_ms)
	SELECT id,?,origin_server_id,role_id,?,best_rank,revision+1,attempt_day,used_attempts,next_refresh_ms FROM merge_cold_arena WHERE id=?`
	if _, err := executor.ExecContext(ctx, query, role.ServerID, rank, seat); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE arena_ladders SET tail_rank=? WHERE server_id=?`, rank, role.ServerID); err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `DELETE FROM merge_cold_arena WHERE id=?`, seat)
	return err
}
