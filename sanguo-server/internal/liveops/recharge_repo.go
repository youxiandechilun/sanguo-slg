package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/pkg/dbtx"
)

func (r *CommercialRepo) ServerOpened(ctx context.Context, server int64) (time.Time, error) {
	var at time.Time
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT opened_at FROM game_servers WHERE server_id=?`, server).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return at, ErrCommercialMissing
	}
	return at, err
}

func (r *CommercialRepo) MergeWindows(ctx context.Context, server int64) ([]MergeWindow, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT id,opened_micros FROM commercial_merge_windows WHERE server_id=? ORDER BY opened_micros,id`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MergeWindow
	for rows.Next() {
		var item MergeWindow
		var opened int64
		if err := rows.Scan(&item.ID, &opened); err != nil {
			return nil, err
		}
		item.Opened = time.UnixMicro(opened).UTC()
		out = append(out, item)
	}
	return out, rows.Err()
}
func (r *CommercialRepo) InsertMergeWindow(ctx context.Context, server int64, w MergeWindow) error {
	db := dbtx.Queryer(ctx, r.db)
	_, err := db.ExecContext(ctx, `INSERT INTO commercial_merge_windows (id,server_id,opened_micros)
VALUES (?,?,?) ON DUPLICATE KEY UPDATE id=id`, w.ID, server, w.Opened.UnixMicro())
	if err != nil {
		return err
	}
	var own, at int64
	if err := db.QueryRowContext(ctx, `SELECT server_id,opened_micros FROM commercial_merge_windows WHERE id=?`, w.ID).Scan(&own, &at); err != nil {
		return err
	}
	if own != server || at != w.Opened.UnixMicro() {
		return ErrCommercialConflict
	}
	return nil
}
func (r *CommercialRepo) RecordMetric(ctx context.Context, row commercialMetric) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	db := dbtx.Queryer(ctx, r.db)
	_, err = db.ExecContext(ctx, `INSERT INTO commercial_metric_events
(id,server_id,origin_server_id,role_id,source_key,metric,value,occurred_micros,absolute)
VALUES (?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, id, row.Role.ServerID, row.Role.OriginServerID, row.Role.RoleID,
		row.Source, row.Metric, row.Value, row.At, row.Absolute)
	if err != nil {
		return err
	}
	var before, at int64
	var absolute bool
	err = db.QueryRowContext(ctx, `SELECT value,occurred_micros,absolute FROM commercial_metric_events
WHERE origin_server_id=? AND role_id=? AND metric=? AND source_key=?`, row.Role.OriginServerID, row.Role.RoleID, row.Metric, row.Source).Scan(&before, &at, &absolute)
	if err != nil {
		return err
	}
	if before != row.Value || at != row.At || absolute != row.Absolute {
		return ErrCommercialConflict
	}
	return nil
}
func (r *CommercialRepo) HasMetric(ctx context.Context, server int64, metric string, start, end time.Time) (bool, error) {
	var exists bool
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM commercial_metric_events
WHERE server_id=? AND metric=? AND occurred_micros>=? AND occurred_micros<? AND value>0)`, server, metric, start.UnixMicro(), end.UnixMicro()).Scan(&exists)
	return exists, err
}
func (r *CommercialRepo) Ranking(ctx context.Context, w rechargeWindow, limit, offset int) ([]rechargeRow, error) {
	var stmt string
	var args []any
	switch w.Metric {
	case paidMetric:
		stmt = `SELECT origin_server_id,role_id,SUM(paid_score),MAX(paid_micros)
FROM commercial_orders WHERE server_id=? AND paid_micros>=? AND paid_micros<? AND posted_micros<? AND (refund_micros=0 OR refund_micros>=?)
GROUP BY origin_server_id,role_id HAVING SUM(paid_score)>0 ORDER BY SUM(paid_score) DESC,MAX(paid_micros),role_id LIMIT ? OFFSET ?`
		args = []any{w.Server, w.Start.UnixMicro(), w.End.UnixMicro(), w.Ready.UnixMicro(), w.Ready.UnixMicro(), limit, offset}
	case spentMetric:
		stmt = `WITH spending AS (
SELECT origin_server_id,player_id,created_at,id,
CASE WHEN delta<0 OR reason IN ('growth.rebirth','commercial.refund') THEN -delta ELSE 0 END AS spend
FROM currency_ledger WHERE server_id=? AND currency_type='gold' AND balance_scope='wallet' AND origin_server_id IS NOT NULL
AND created_at>=? AND created_at<? AND reason NOT LIKE 'imperial.auction.%' AND reason<>'inventory.exchange'
)
SELECT origin_server_id,player_id,SUM(spend),CAST(UNIX_TIMESTAMP(MAX(created_at))*1000000 AS SIGNED) FROM spending
WHERE spend<>0 GROUP BY origin_server_id,player_id HAVING SUM(spend)>0
ORDER BY SUM(spend) DESC,MAX(created_at),MAX(id),player_id LIMIT ? OFFSET ?`
		args = []any{w.Server, w.Start.UTC(), w.End.UTC(), limit, offset}
	default:
		stmt = `WITH snapshot_values AS (
SELECT origin_server_id,role_id,value,occurred_micros,ROW_NUMBER() OVER (
PARTITION BY origin_server_id,role_id ORDER BY occurred_micros DESC,id DESC) AS ordinal
FROM commercial_metric_events
WHERE server_id=? AND metric=? AND occurred_micros<? AND absolute=TRUE
), all_scores AS (
SELECT origin_server_id,role_id,value AS score,occurred_micros AS reached FROM snapshot_values WHERE ordinal=1
UNION ALL
SELECT origin_server_id,role_id,SUM(value),MAX(occurred_micros) FROM commercial_metric_events
WHERE server_id=? AND metric=? AND occurred_micros>=? AND occurred_micros<? AND absolute=FALSE GROUP BY origin_server_id,role_id
)
SELECT origin_server_id,role_id,SUM(score),MAX(reached) FROM all_scores
GROUP BY origin_server_id,role_id HAVING SUM(score)>0
ORDER BY SUM(score) DESC,MAX(reached),role_id LIMIT ? OFFSET ?`
		args = []any{w.Server, w.Metric, w.End.UnixMicro(), w.Server, w.Metric, w.Start.UnixMicro(), w.End.UnixMicro(), limit, offset}
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rechargeRow
	for rows.Next() {
		row := rechargeRow{}
		row.Role.ServerID = w.Server
		if err := rows.Scan(&row.Role.OriginServerID, &row.Role.RoleID, &row.Score, &row.At); err != nil {
			return nil, err
		}
		row.Rank = offset + len(out) + 1
		out = append(out, row)
	}
	return out, rows.Err()
}
func (r *CommercialRepo) LockSettlement(ctx context.Context, server int64, key string) (bool, error) {
	id, err := r.ids.Next()
	if err != nil {
		return false, err
	}
	db := dbtx.Queryer(ctx, r.db)
	_, err = db.ExecContext(ctx, `INSERT INTO commercial_settlements (id,server_id,period_key) VALUES (?,?,?)
ON DUPLICATE KEY UPDATE id=id`, id, server, key)
	if err != nil {
		return false, err
	}
	var done bool
	err = db.QueryRowContext(ctx, `SELECT settled FROM commercial_settlements WHERE server_id=? AND period_key=? FOR UPDATE`, server, key).Scan(&done)
	return done, err
}
func (r *CommercialRepo) MarkSettlement(ctx context.Context, server int64, key string) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE commercial_settlements SET settled=TRUE WHERE server_id=? AND period_key=?`, server, key)
	return err
}
func (r *CommercialRepo) FrozenRanking(ctx context.Context, server int64, key string) ([]rechargeRow, bool, error) {
	var data []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT snapshot_json FROM commercial_settlements WHERE server_id=? AND period_key=?`, server, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil || len(data) == 0 {
		return nil, false, err
	}
	var rows []rechargeRow
	err = json.Unmarshal(data, &rows)
	return rows, err == nil, err
}
func (r *CommercialRepo) FreezeRanking(ctx context.Context, server int64, key string, rows []rechargeRow) error {
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE commercial_settlements SET snapshot_json=? WHERE server_id=? AND period_key=? AND snapshot_json IS NULL`,
		string(data), server, key)
	return err
}
