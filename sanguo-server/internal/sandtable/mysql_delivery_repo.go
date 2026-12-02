package sandtable

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) SaveReport(ctx context.Context, state *ShardState, report *Report) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	report.ID = id
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO sandtable_reports(id,server_id,map_id,body) VALUES(?,?,?,?)`, id, state.Server, state.ID, body)
	return err
}

func (r *MySQLRepo) Report(ctx context.Context, role model.Role, id int64) (Report, error) {
	const query = `SELECT r.body FROM sandtable_reports r JOIN sandtable_maps m ON m.id=r.map_id
	JOIN sandtable_signups u ON u.server_id=m.server_id AND u.week_key=m.week_key AND u.shard_number=m.shard_number
	WHERE r.id=? AND u.origin_server_id=? AND u.role_id=?`
	var out Report
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, id, role.OriginServerID, role.RoleID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return Report{}, err
	}
	return out, nil
}

func (r *MySQLRepo) ReportSummaries(ctx context.Context, role model.Role, week int, before int64, limit int) ([]ReportSummary, error) {
	const findSeat = `SELECT m.id,s.seat FROM sandtable_signups u
		JOIN sandtable_maps m ON m.server_id=u.server_id AND m.week_key=u.week_key AND m.shard_number=u.shard_number
		JOIN JSON_TABLE(CONVERT(m.body USING utf8mb4),'$.seats[*]' COLUMNS(
			seat FOR ORDINALITY, role_id BIGINT PATH '$.role.role_id', origin_id INT PATH '$.role.origin_server_id'
		)) s ON s.role_id=u.role_id AND s.origin_id=u.origin_server_id
		WHERE u.origin_server_id=? AND u.role_id=? AND u.week_key=?`
	q := dbtx.Queryer(ctx, r.db)
	var mapID int64
	var seat uint8
	result := make([]ReportSummary, 0, limit)
	err := q.QueryRowContext(ctx, findSeat, role.OriginServerID, role.RoleID, week).Scan(&mapID, &seat)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	const summaries = `SELECT r.id,s.resolved_at,s.node,s.attacker,s.defender,s.bandit,s.score,s.winner_side
		FROM sandtable_reports r JOIN JSON_TABLE(CONVERT(r.body USING utf8mb4),'$' COLUMNS(
			resolved_at BIGINT PATH '$.resolved_at', node TINYINT UNSIGNED PATH '$.node',
			attacker TINYINT UNSIGNED PATH '$.attacker', defender TINYINT UNSIGNED PATH '$.defender',
			bandit TINYINT UNSIGNED PATH '$.bandit', score BIGINT PATH '$.score',
			winner_side TINYINT PATH '$.replay.winner_side'
		)) s ON s.attacker=? OR s.defender=?
		WHERE r.map_id=? AND r.id<? ORDER BY r.id DESC LIMIT ?`
	rows, err := q.QueryContext(ctx, summaries, seat, seat, mapID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var row ReportSummary
		if err := rows.Scan(&row.ID, &row.At, &row.Node, &row.Attacker, &row.Defender, &row.Bandit, &row.Score, &row.WinnerSide); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *MySQLRepo) Enqueue(ctx context.Context, entry Delivery) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	body, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	const query = `INSERT INTO sandtable_deliveries(id,server_id,map_id,origin_server_id,role_id,event_key,body) VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE event_key=event_key`
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, query, id, entry.Role.ServerID, entry.MapID, entry.Role.OriginServerID, entry.Role.RoleID, entry.Key, body)
	return err
}

func (r *MySQLRepo) Pending(ctx context.Context, server int64, limit int) ([]Delivery, error) {
	const query = `SELECT d.id,d.body,p.server_id FROM sandtable_deliveries d LEFT JOIN players p ON p.origin_server_id=d.origin_server_id AND p.player_id=d.role_id
	WHERE d.server_id=? AND d.pending=TRUE ORDER BY d.id LIMIT ?`
	if limit < 1 || limit > 256 {
		return nil, ErrInvalid
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, server, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Delivery
	for rows.Next() {
		var id int64
		var raw []byte
		var current sql.NullInt64
		if err := rows.Scan(&id, &raw, &current); err != nil {
			return nil, err
		}
		var row Delivery
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		row.ID = id
		if current.Valid {
			row.Role.ServerID = current.Int64
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) Acknowledge(ctx context.Context, id int64) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sandtable_deliveries SET pending=FALSE WHERE id=?`, id)
	return err
}
