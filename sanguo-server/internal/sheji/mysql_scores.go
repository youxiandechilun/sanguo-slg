package sheji

import (
	"context"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) AddScore(ctx context.Context, role model.Role, week int, points int64, reached int64) error {
	if points <= 0 {
		return nil
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO sheji_scores (
		id,server_id,origin_server_id,role_id,week_key,score,reached_seconds
	) VALUES (?,?,?,?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE
		sheji_scores.score=sheji_scores.score+incoming.score,
		sheji_scores.reached_seconds=GREATEST(sheji_scores.reached_seconds,incoming.reached_seconds)`,
		id, role.ServerID, role.OriginServerID, role.RoleID, week, points, reached)
	return err
}

func (r *MySQLRepo) StandingPage(ctx context.Context, serverID int64, week, offset, limit int) ([]Standing, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT origin_server_id,role_id,score,reached_seconds
		FROM sheji_scores WHERE server_id=? AND week_key=? AND score>0
		ORDER BY score DESC,reached_seconds,role_id LIMIT ? OFFSET ?`, serverID, week, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Standing, 0, limit)
	for rows.Next() {
		s := Standing{Role: model.Role{ServerID: serverID}, Rank: offset + len(out) + 1}
		if err := rows.Scan(&s.Role.OriginServerID, &s.Role.RoleID, &s.Score, &s.Reached); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) MarkRank(ctx context.Context, role model.Role, week, rank int) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sheji_scores SET final_rank=?
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND week_key=?`,
		rank, role.ServerID, role.OriginServerID, role.RoleID, week)
	return err
}

const liveRankQuery = `WITH points AS (
	SELECT origin_server_id, role_id, score, reached_seconds FROM sheji_scores WHERE server_id=? AND week_key=?
	UNION ALL
	SELECT c.owner_origin_server_id,c.owner_player_id,0,0 FROM sheji_cities c
	WHERE c.server_id=? AND c.owner_player_id IS NOT NULL AND NOT EXISTS (
		SELECT 1 FROM sheji_scores s WHERE s.server_id=c.server_id AND s.week_key=? AND s.role_id=c.owner_player_id
	)
), increments AS (
	SELECT p.origin_server_id,p.role_id,p.score,p.reached_seconds,
		COALESCE(UNIX_TIMESTAMP(c.last_paid_at), 0) AS from_seconds,
		COALESCE(c.score_rate, 0) AS rate_per_hour,
		COALESCE(c.score_remainder, 0) AS remainder,
		COALESCE(FLOOR((GREATEST(0,?-CAST(UNIX_TIMESTAMP(c.last_paid_at) AS SIGNED)) * c.score_rate + c.score_remainder)/3600),0) AS gain
	FROM points p LEFT JOIN (
		SELECT server_id,owner_origin_server_id,owner_player_id,last_paid_at,score_per_hour AS score_rate,score_remainder
		FROM sheji_cities WHERE server_id=? AND owner_player_id IS NOT NULL
	) c ON c.owner_player_id=p.role_id AND c.owner_origin_server_id=p.origin_server_id
), totals AS (
	SELECT origin_server_id,role_id,score+gain AS total,
		CASE WHEN gain>0 THEN CAST(from_seconds AS SIGNED)+CEIL((gain*3600-remainder)/rate_per_hour) ELSE reached_seconds END AS reached
	FROM increments
), places AS (
	SELECT origin_server_id,role_id,total,reached,ROW_NUMBER() OVER (ORDER BY total DESC,reached,role_id) AS place
	FROM totals WHERE total>0
)
SELECT origin_server_id,role_id,CAST(total AS SIGNED),CAST(reached AS SIGNED),place
FROM places WHERE place<=100 OR (role_id=? AND origin_server_id=?) ORDER BY place`

func (r *MySQLRepo) Rankings(ctx context.Context, role model.Role, week int, now int64, active bool) ([]Standing, error) {
	const history = `SELECT origin_server_id,role_id,score,reached_seconds,final_rank FROM sheji_scores
		WHERE server_id=? AND week_key=? AND final_rank IS NOT NULL
			AND (final_rank<=100 OR (role_id=? AND origin_server_id=?)) ORDER BY final_rank`
	var query string
	var args []any
	if active {
		query, args = liveRankQuery, []any{role.ServerID, week, role.ServerID, week, now, role.ServerID, role.RoleID, role.OriginServerID}
	} else {
		query, args = history, []any{role.ServerID, week, role.RoleID, role.OriginServerID}
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Standing, 0, 101)
	for rows.Next() {
		standing := Standing{Role: model.Role{ServerID: role.ServerID}}
		if err := rows.Scan(&standing.Role.OriginServerID, &standing.Role.RoleID, &standing.Score, &standing.Reached, &standing.Rank); err != nil {
			return nil, err
		}
		out = append(out, standing)
	}
	return out, rows.Err()
}
