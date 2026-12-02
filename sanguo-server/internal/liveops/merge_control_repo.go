package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

func mergeList(values []int64) (string, []any) {
	marks := make([]string, len(values))
	args := make([]any, len(values))
	for i, value := range values {
		marks[i], args[i] = "?", value
	}
	return "(" + strings.Join(marks, ",") + ")", args
}

func (s *MergeService) batch(ctx context.Context, key string, lock bool) (mergeRecord, bool, error) {
	query := `SELECT id,fingerprint,batch_status,plan_json FROM merge_batches WHERE request_id=?`
	if lock {
		query += " FOR UPDATE"
	}
	var row mergeRecord
	var id int64
	var hash, raw []byte
	err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, query, key).Scan(&id, &hash, &row.Status, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	if err != nil {
		return row, false, err
	}
	if len(hash) != len(row.Hash) {
		return row, false, ErrMergeReconcile
	}
	copy(row.Hash[:], hash)
	if err = json.Unmarshal(raw, &row.Plan); err != nil {
		return mergeRecord{}, false, err
	}
	row.Plan.ID = id
	return row, true, nil
}

func (s *MergeService) buildPlan(ctx context.Context, req MergeRequest, monday, at time.Time, lock bool) (MergePlan, error) {
	plan := MergePlan{Request: req, WindowFrom: monday.Add(s.rules.from), WindowUntil: monday.Add(s.rules.until), Stage: "planned"}
	params, args := mergeList(req.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	query := `SELECT server_id,server_name,status,opened_at FROM game_servers WHERE server_id IN ` + params + ` ORDER BY server_id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := executor.QueryContext(ctx, query, args...)
	if err != nil {
		return plan, err
	}
	for rows.Next() {
		var source MergeServer
		if err := rows.Scan(&source.ID, &source.Name, &source.Status, &source.OpenedAt); err != nil {
			rows.Close()
			return plan, err
		}
		plan.Servers = append(plan.Servers, source)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return plan, err
	}
	if len(plan.Servers) != len(req.Sources) {
		plan.Blockers = append(plan.Blockers, "区服列表包含不存在的区服")
	}
	if !req.ConfirmNeighborhood {
		plan.Blockers = append(plan.Blockers, "需确认区服地理位置和开服日期相近")
	}
	start, end := mergeDay(clock.DayStart(at).AddDate(0, 0, -7)), mergeDay(clock.DayStart(at))
	for i := range plan.Servers {
		source := &plan.Servers[i]
		if source.Status != 1 && source.Status != 4 {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("区服 %d 当前并非独立营业逻辑服", source.ID))
		}
		const activity = `SELECT COUNT(DISTINCT a.day_key,COALESCE(p.account_id,c.account_id,CONCAT('#role:',a.role_id))),COUNT(DISTINCT a.day_key)
		 FROM game_role_activity_days a
		 LEFT JOIN players p ON p.player_id=a.role_id AND p.origin_server_id=a.origin_server_id
		 LEFT JOIN merge_cold_players c ON c.player_id=a.role_id AND c.origin_server_id=a.origin_server_id
		 WHERE a.server_id=? AND a.day_key>=? AND a.day_key<?`
		if err := executor.QueryRowContext(ctx, activity, source.ID, start, end).Scan(&source.ActivitySum, &source.ActiveDays); err != nil {
			return plan, err
		}
		source.MeanDAU = float64(source.ActivitySum) / 7
		if source.ActivitySum > s.rules.MaxDAU*7 {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("区服 %d 七日平均活跃超过 %d 人", source.ID, s.rules.MaxDAU))
		}
	}
	return plan, nil
}

func (s *MergeService) createBatch(ctx context.Context, row mergeRecord) error {
	plan := row.Plan
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	executor := dbtx.Queryer(ctx, s.db)
	const put = `INSERT INTO merge_batches(id,server_id,request_id,fingerprint,monday_key,freeze_from,freeze_until,batch_status,plan_json) VALUES(?,?,?,?,?,?,?,?,?)`
	if _, err = executor.ExecContext(ctx, put, plan.ID, plan.Request.Target, plan.Request.BatchID, row.Hash[:], mergeDay(plan.WindowFrom), plan.WindowFrom.UTC(), plan.WindowUntil.UTC(), row.Status, string(data)); err != nil {
		return err
	}
	for _, source := range plan.Servers {
		if _, err := executor.ExecContext(ctx, `INSERT INTO merge_batch_servers(batch_id,server_id,prior_status) VALUES(?,?,?)`, plan.ID, source.ID, source.Status); err != nil {
			return err
		}
	}
	return nil
}

func (s *MergeService) saveBatch(ctx context.Context, row mergeRecord) error {
	data, err := json.Marshal(row.Plan)
	if err != nil {
		return err
	}
	const query = `UPDATE merge_batches SET batch_status=?,plan_json=?,applied_at=? WHERE id=? AND fingerprint=?`
	_, err = dbtx.Queryer(ctx, s.db).ExecContext(ctx, query, row.Status, string(data), row.Plan.AppliedAt, row.Plan.ID, row.Hash[:])
	return err
}

func (s *MergeService) checkOverlap(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	query := `SELECT EXISTS(SELECT 1 FROM merge_batch_servers s JOIN merge_batches b ON b.id=s.batch_id
	 WHERE s.server_id IN ` + marks + ` AND b.monday_key=? AND b.request_id<>? AND b.batch_status IN (?,?))`
	var overlap bool
	if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, query, append(args, mergeDay(plan.WindowFrom), plan.Request.BatchID, mergePlanned, mergeFrozen)...).Scan(&overlap); err != nil {
		return err
	}
	if overlap {
		return ErrMergeConflict
	}
	return nil
}

func (s *MergeService) setMaintenance(ctx context.Context, plan MergePlan) error {
	marks, args := mergeList(plan.Request.Sources)
	executor := dbtx.Queryer(ctx, s.db)
	if _, err := executor.ExecContext(ctx, `UPDATE merge_batch_servers x JOIN game_servers g ON g.server_id=x.server_id SET x.prior_status=g.status WHERE x.batch_id=?`, plan.ID); err != nil {
		return err
	}
	changed, err := executor.ExecContext(ctx, `UPDATE game_servers SET status=2 WHERE status IN (1,4) AND server_id IN `+marks, args...)
	if err != nil {
		return err
	}
	rows, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if rows != int64(len(plan.Request.Sources)) {
		return ErrMergeConflict
	}
	return nil
}

func (s *MergeService) RecoverExpired(ctx context.Context, at time.Time) error {
	const query = `SELECT request_id FROM merge_batches WHERE batch_status IN (?,?) AND freeze_until<=? ORDER BY freeze_until,id LIMIT 32`
	rows, err := dbtx.Queryer(ctx, s.db).QueryContext(ctx, query, mergePlanned, mergeFrozen, at.UTC())
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var result error
	for _, key := range keys {
		if err := s.reopen(ctx, key, true); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (s *MergeService) reopen(ctx context.Context, key string, expiredOnly bool) error {
	return dbtx.Within(ctx, s.db, func(tx context.Context) error {
		row, found, err := s.batch(tx, key, true)
		if err != nil || !found || row.Status != mergePlanned && row.Status != mergeFrozen {
			return err
		}
		if expiredOnly && s.now().Before(row.Plan.WindowUntil) {
			return nil
		}
		if row.Status == mergeFrozen {
			const release = `UPDATE game_servers g JOIN merge_batch_servers a ON a.server_id=g.server_id
			SET g.status=a.prior_status WHERE a.batch_id=? AND g.status=2`
			if _, err := dbtx.Queryer(tx, s.db).ExecContext(tx, release, row.Plan.ID); err != nil {
				return err
			}
		}
		row.Status, row.Plan.Stage = mergeAborted, "aborted"
		return s.saveBatch(tx, row)
	})
}

func (s *MergeService) AllowJob(ctx context.Context, server int64, job string, at time.Time) (bool, error) {
	var active bool
	if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM game_servers WHERE server_id=? AND status IN (1,4))`, server).Scan(&active); err != nil || !active {
		return false, err
	}
	if job == "sandtable_phase" {
		return s.AllowGameplay(ctx, server, "sandtable", at)
	}
	return true, nil
}

func (s *MergeService) AllowGameplay(ctx context.Context, server int64, mode string, at time.Time) (bool, error) {
	if mode != "sandtable" && mode != "sheji" {
		return true, nil
	}
	const query = `SELECT EXISTS(SELECT 1 FROM merge_batches b JOIN merge_batch_servers a ON a.batch_id=b.id
	 WHERE a.server_id=? AND b.monday_key=? AND b.freeze_until>? AND b.batch_status IN (?,?))`
	var paused bool
	err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, query, server, mergeDay(clock.WeekStart(at)), at.UTC(), mergePlanned, mergeFrozen).Scan(&paused)
	return !paused, err
}

func (s *MergeService) FoldedSources(ctx context.Context, target int64) ([]FoldedMergeSource, error) {
	if target <= 0 {
		return nil, ErrMergeInvalid
	}
	const query = `SELECT g.server_id,MAX(b.applied_at) FROM game_servers g
	 JOIN merge_batch_servers a ON a.server_id=g.server_id
	 JOIN merge_batches b ON b.id=a.batch_id AND b.server_id<>g.server_id AND b.batch_status=?
	 WHERE g.status=3 AND g.merged_into_server_id=?
	 GROUP BY g.server_id ORDER BY g.server_id`
	rows, err := dbtx.Queryer(ctx, s.db).QueryContext(ctx, query, mergeCommitted, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FoldedMergeSource
	for rows.Next() {
		var origin FoldedMergeSource
		if err := rows.Scan(&origin.ServerID, &origin.Cutover); err != nil {
			return nil, err
		}
		out = append(out, origin)
	}
	return out, rows.Err()
}
