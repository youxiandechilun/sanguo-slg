package liveops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
	"time"
)

func (s *MergeService) lockPopulation(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	query := `SELECT server_id,status FROM game_servers WHERE server_id IN ` + marks + ` ORDER BY server_id FOR UPDATE`
	rows, err := executor.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var id int64
		var status int
		if err := rows.Scan(&id, &status); err != nil {
			rows.Close()
			return err
		}
		if status != 2 {
			rows.Close()
			return ErrMergeConflict
		}
		count++
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if count != len(plan.Request.Sources) {
		return ErrMergeConflict
	}
	// Gates are now closed to new requests. Lock the full workload in global ID order
	// to drain callers that authenticated before the freeze.
	query = `SELECT player_id FROM players WHERE server_id IN ` + marks + ` ORDER BY player_id FOR UPDATE`
	rows, err = executor.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, table := range []string{"players", "merge_cold_players"} {
		query = `INSERT INTO merge_batch_roles(batch_id,server_id,origin_server_id,role_id) SELECT ?,server_id,origin_server_id,player_id FROM ` + table + ` WHERE server_id IN ` + marks
		params := append([]any{plan.ID}, args...)
		if _, err := executor.ExecContext(ctx, query, params...); err != nil {
			return fmt.Errorf("record merge population %s: %w", table, err)
		}
	}
	return nil
}

func (s *MergeService) ensureSettled(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	checks := []struct{ name, table, tail string }{
		{"sandtable map", "sandtable_maps", ` AND settled=FALSE`},
		{"sandtable delivery", "sandtable_deliveries", ` AND pending=TRUE`},
		{"demon ranking", "pve_demon_periods", ` AND completed=FALSE`},
		{"arena day", "arena_days", ` AND delivered=FALSE`},
		{"payment posting", "commercial_orders", ` AND paid_fen>0 AND posted_micros<=0`},
		{"imperial bracket or auction", "imperial_state", ` AND scope_id=0 AND state_key LIKE 'war:%'
		 AND ((COALESCE(JSON_LENGTH(JSON_EXTRACT(body_json,'$.Final')),0)>0 AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.Settled')),'false')<>'true')
		 OR (COALESCE(JSON_LENGTH(JSON_EXTRACT(body_json,'$.Auction')),0)>0 AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.AuctionDone')),'false')<>'true'))`},
	}
	for _, c := range checks {
		var pending bool
		query := `SELECT EXISTS(SELECT 1 FROM ` + c.table + ` WHERE server_id IN ` + marks + c.tail + `)`
		if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, query, args...).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return fmt.Errorf("%s: %w", c.name, ErrMergeUnsettled)
		}
	}
	return nil
}

func (s *MergeService) ensureNeutral(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	var owned bool
	const filter = ` AND owner_player_id IS NOT NULL)`
	if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sheji_cities WHERE server_id IN `+marks+filter, args...).Scan(&owned); err != nil {
		return err
	}
	if owned {
		return fmt.Errorf("city ownership remains after compensation: %w", ErrMergeUnsettled)
	}
	var count int
	if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM sheji_cities WHERE server_id=?`, plan.Request.Target).Scan(&count); err != nil {
		return err
	}
	if count != s.rules.cityCount {
		return fmt.Errorf("neutral target cities %d/%d: %w", count, s.rules.cityCount, ErrMergeReconcile)
	}
	return nil
}

// Only current, origin-scoped projections follow the logical route. Event instances,
// their historical rankings, payment orders, and the appended ledger retain source server IDs.
func (s *MergeService) moveActiveState(ctx context.Context, plan MergePlan, at time.Time) error {
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	roleTables := []struct{ table, role string }{
		{"player_generals", "player_id"}, {"player_formations", "player_id"}, {"player_items", "player_id"},
		{"inventory_stacks", "player_id"}, {"inventory_overflow", "player_id"}, {"formation_defenses", "role_id"},
		{"growth_role_state", "role_id"}, {"growth_refundable_spends", "role_id"}, {"growth_instances", "role_id"},
		{"recruit_hall_state", "role_id"}, {"pve_records", "role_id"}, {"game_mail", "role_id"}, {"sheji_orders", "role_id"},
		{"game_account_sessions", "role_id"}, {"game_role_activity_days", "role_id"},
		{"liveops_task_profiles", "role_id"}, {"liveops_task_days", "role_id"}, {"liveops_task_events", "role_id"},
		{"liveops_task_uniques", "role_id"}, {"liveops_task_receipts", "role_id"},
		{"game_chat_messages", "role_id"}, {"game_chat_mutes", "role_id"}, {"game_chat_reviews", "role_id"},
		{"chat_action_receipts", "role_id"}, {"game_chat_invites", "role_id"}, {"game_notice_sources", "role_id"},
		{"commercial_profiles", "role_id"}, {"commercial_buckets", "role_id"}, {"commercial_commands", "role_id"},
		{"activity_player_states", "role_id"}, {"activity_event_receipts", "role_id"}, {"activity_action_receipts", "role_id"},
	}
	for _, entry := range roleTables {
		query := `UPDATE ` + entry.table + ` t JOIN merge_batch_roles m ON m.batch_id=? AND m.role_id=t.` + entry.role + ` SET t.server_id=? WHERE t.server_id IN ` + marks
		if _, err := executor.ExecContext(ctx, query, append([]any{plan.ID, plan.Request.Target}, args...)...); err != nil {
			return fmt.Errorf("migrate %s route: %w", entry.table, err)
		}
	}
	move := append([]any{plan.Request.Target}, args...)
	const player = `UPDATE players SET server_id=? WHERE server_id IN `
	if _, err := executor.ExecContext(ctx, player+marks, move...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE merge_cold_players SET server_id=? WHERE server_id IN `+marks, move...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE merge_cold_arena SET server_id=? WHERE server_id IN `+marks, move...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE legion_members SET server_id=? WHERE server_id IN `+marks, move...); err != nil {
		return err
	}
	legionArgs := append([]any{plan.Request.Target, s.rules.PostMergeCapacity}, args...)
	if _, err := executor.ExecContext(ctx, `UPDATE legions SET origin_server_id=COALESCE(origin_server_id,server_id),server_id=?,max_members=? WHERE server_id IN `+marks, legionArgs...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE imperial_state SET server_id=? WHERE scope_id>0 AND server_id IN `+marks, move...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE game_chat_relations SET server_id=? WHERE server_id IN `+marks, move...); err != nil {
		return err
	}
	return s.moveSandtableRegistration(ctx, plan, at)
}

func (s *MergeService) moveSandtableRegistration(ctx context.Context, plan MergePlan, at time.Time) error {
	week := mergeDay(clock.WeekStart(at))
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	var prepared bool
	query := `SELECT EXISTS(SELECT 1 FROM sandtable_weeks WHERE server_id IN ` + marks + ` AND week_key=? AND prepared=TRUE)`
	if err := executor.QueryRowContext(ctx, query, append(args, week)...).Scan(&prepared); err != nil {
		return err
	}
	if prepared {
		return fmt.Errorf("current-week Sandtable already frozen: %w", ErrMergeUnsettled)
	}
	query = `UPDATE sandtable_signups SET server_id=?,body=JSON_SET(CONVERT(body USING utf8mb4),'$.role.server_id',?) WHERE week_key=? AND shard_number=0 AND server_id IN ` + marks
	params := append([]any{plan.Request.Target, plan.Request.Target, week}, args...)
	result, err := executor.ExecContext(ctx, query, params...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	id, err := s.ids.Next()
	if err != nil {
		return err
	}
	const create = `INSERT INTO sandtable_weeks (id,server_id,week_key) VALUES (?,?,?) ON DUPLICATE KEY UPDATE week_key=week_key`
	_, err = executor.ExecContext(ctx, create, id, plan.Request.Target, week)
	return err
}

func (s *MergeService) rebuildArena(ctx context.Context, plan MergePlan, at time.Time) error {
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	query := `INSERT INTO merge_arena_rank_stage(batch_id,server_id,seat_id,new_rank)
	SELECT ?,?,a.id,ROW_NUMBER() OVER (ORDER BY a.seat_rank,p.power DESC,p.player_id)
	FROM arena_seats a JOIN players p ON p.player_id=a.role_id AND p.origin_server_id=a.origin_server_id WHERE a.server_id IN ` + marks
	if _, err := executor.ExecContext(ctx, query, append([]any{plan.ID, plan.Request.Target}, args...)...); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `UPDATE arena_seats a JOIN merge_arena_rank_stage st ON st.batch_id=? AND st.seat_id=a.id SET a.seat_rank=-a.seat_rank`, plan.ID); err != nil {
		return err
	}
	const update = `UPDATE arena_seats a JOIN merge_arena_rank_stage st ON st.batch_id=? AND st.seat_id=a.id
	 SET a.server_id=st.server_id,a.seat_rank=st.new_rank,a.revision=a.revision+1`
	if _, err := executor.ExecContext(ctx, update, plan.ID); err != nil {
		return err
	}
	var count int
	if err := executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM merge_arena_rank_stage WHERE batch_id=?`, plan.ID).Scan(&count); err != nil {
		return err
	}
	const set = `INSERT INTO arena_ladders(server_id,tail_rank,started_ms) VALUES (?,?,?) AS incoming ON DUPLICATE KEY UPDATE tail_rank=incoming.tail_rank`
	_, err := executor.ExecContext(ctx, set, plan.Request.Target, count, at.UnixMilli())
	return err
}

func (s *MergeService) switchRoutes(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	target := plan.Request.Target
	if _, err := executor.ExecContext(ctx, `UPDATE game_servers SET merged_into_server_id=? WHERE status=3 AND merged_into_server_id IN `+marks, append([]any{target}, args...)...); err != nil {
		return err
	}
	const merge = `UPDATE game_servers SET status=3,merged_into_server_id=? WHERE server_id<>? AND status=2 AND server_id IN `
	changed, err := executor.ExecContext(ctx, merge+marks, append([]any{target, target}, args...)...)
	if err != nil {
		return err
	}
	rows, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if rows != int64(len(plan.Request.Sources)-1) {
		return ErrMergeConflict
	}
	changed, err = executor.ExecContext(ctx, `UPDATE game_servers SET status=4,merged_into_server_id=NULL WHERE server_id=? AND status=2`, target)
	if err != nil {
		return err
	}
	rows, err = changed.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return sql.ErrNoRows
	}
	return nil
}
