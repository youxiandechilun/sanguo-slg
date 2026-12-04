package leaderboard

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (s *Service) ProjectPlayer(ctx context.Context, role model.Role) error {
	return s.projectPlayer(ctx, role, true)
}

func (s *Service) projectPlayer(ctx context.Context, role model.Role, invalidate bool) error {
	return dbtx.Within(ctx, s.db, func(tx context.Context) error {
		powers, version, err := s.teams.RankedPowers(tx, role)
		if err != nil {
			return err
		}
		db := dbtx.Queryer(tx, s.db)
		var old formation.RankedPowers
		var oldVersion string
		err = db.QueryRowContext(tx, `SELECT strongest,primary_power,catalog_version FROM leaderboard_player_power
			WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).
			Scan(&old.Strongest, &old.Primary, &oldVersion)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if old == powers && oldVersion == version {
			return nil
		}
		at := s.now().UnixMicro()
		if powers.Strongest > 0 {
			if err := s.recordReached(tx, Power, role.OriginServerID, role.RoleID, strconv.FormatInt(powers.Strongest, 10), at); err != nil {
				return err
			}
		}
		const write = `INSERT INTO leaderboard_player_power
			(origin_server_id,role_id,strongest,primary_power,catalog_version) VALUES(?,?,?,?,?) AS incoming
			ON DUPLICATE KEY UPDATE strongest=incoming.strongest,primary_power=incoming.primary_power,catalog_version=incoming.catalog_version`
		if _, err := db.ExecContext(tx, write, role.OriginServerID, role.RoleID, powers.Strongest, powers.Primary, version); err != nil {
			return err
		}
		if powers.Strongest != old.Strongest {
			if _, err := db.ExecContext(tx, `UPDATE players SET power=? WHERE server_id=? AND origin_server_id=? AND player_id=?`,
				powers.Strongest, role.ServerID, role.OriginServerID, role.RoleID); err != nil {
				return err
			}
		}
		if powers.Primary != old.Primary {
			var legion int64
			if err := db.QueryRowContext(tx, `SELECT legion_id FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?`,
				role.ServerID, role.OriginServerID, role.RoleID).Scan(&legion); err != nil {
				return err
			}
			if err := s.recordLegion(tx, role.ServerID, legion, at); err != nil {
				return err
			}
		}
		if invalidate {
			s.invalidatePower(tx, role.ServerID)
		}
		return nil
	})
}

func (s *Service) ProjectMembership(ctx context.Context, role model.Role, previousID, nextID int64) error {
	return dbtx.Within(ctx, s.db, func(tx context.Context) error {
		at := s.now().UnixMicro()
		// Acquire both board rows in increasing ID order if a future membership operation changes both.
		for _, id := range [...]int64{min(previousID, nextID), max(previousID, nextID)} {
			if err := s.recordLegion(tx, role.ServerID, id, at); err != nil {
				return err
			}
		}
		s.invalidatePower(tx, role.ServerID)
		return nil
	})
}

func (s *Service) invalidatePower(ctx context.Context, server int64) {
	dbtx.AfterCommit(ctx, func() {
		s.cache.invalidate(context.WithoutCancel(ctx), cache.KeyRankPower(int32(server)), cache.KeyRankLegion(int32(server)))
	})
}

func (s *Service) recordReached(ctx context.Context, board string, scopeID, id int64, score string, at int64) error {
	const q = `INSERT INTO leaderboard_reached (board,scope_id,entity_id,score,reached_micros)
		VALUES(?,?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE reached_micros=LEAST(leaderboard_reached.reached_micros,incoming.reached_micros)`
	_, err := dbtx.Queryer(ctx, s.db).ExecContext(ctx, q, board, scopeID, id, score, at)
	return err
}

func (s *Service) recordLegion(ctx context.Context, server, legion, at int64) error {
	if legion <= 0 {
		return nil
	}
	// A zero-total sentinel serializes concurrent recalculation of this legion
	// without locking the live legion record in the opposite gameplay lock order.
	if err := s.recordReached(ctx, Legion, server, legion, "0", 0); err != nil {
		return err
	}
	const total = `SELECT CAST(COALESCE(SUM(powers.primary_power),0) AS CHAR)
		FROM legion_members m JOIN players p ON p.server_id=m.server_id AND p.player_id=m.player_id
		JOIN leaderboard_player_power powers ON powers.origin_server_id=p.origin_server_id AND powers.role_id=p.player_id
		WHERE m.server_id=? AND m.legion_id=?`
	var score string
	if err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, total, server, legion).Scan(&score); err != nil {
		return err
	}
	if score == "0" {
		return nil
	}
	return s.recordReached(ctx, Legion, server, legion, score, at)
}

func (s *Service) hydratePower(ctx context.Context, server int64) error {
	const missing = `SELECT p.origin_server_id,p.player_id FROM players p
		LEFT JOIN leaderboard_player_power r ON r.origin_server_id=p.origin_server_id AND r.role_id=p.player_id
		WHERE p.server_id=? AND p.player_id>? AND p.origin_server_id IS NOT NULL
		AND (r.role_id IS NULL OR r.catalog_version<>?)
		AND EXISTS (SELECT 1 FROM player_formations f WHERE f.server_id=p.server_id AND f.player_id=p.player_id)
		ORDER BY p.player_id LIMIT 128`
	var after int64
	version := s.teams.RankCatalogVersion()
	for {
		rows, err := s.db.QueryContext(ctx, missing, server, after, version)
		if err != nil {
			return err
		}
		roles := make([]model.Role, 0, 128)
		for rows.Next() {
			role := model.Role{ServerID: server}
			if err := rows.Scan(&role.OriginServerID, &role.RoleID); err != nil {
				rows.Close()
				return err
			}
			roles = append(roles, role)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, role := range roles {
			if err := s.projectPlayer(ctx, role, false); err != nil && !errors.Is(err, formation.ErrNotFound) {
				return err
			}
			after = role.RoleID
		}
		if len(roles) < 128 {
			return nil
		}
	}
}

const powerRows = `WITH scored AS (
	SELECT p.player_id AS id,p.origin_server_id,p.nickname AS name,s.strongest AS score,
		h.reached_micros
	FROM players p JOIN leaderboard_player_power s ON s.origin_server_id=p.origin_server_id AND s.role_id=p.player_id
	JOIN leaderboard_reached h ON h.board='power' AND h.scope_id=p.origin_server_id AND h.entity_id=p.player_id AND h.score=s.strongest
	WHERE p.server_id=? AND s.strongest>0
), placed AS (
	SELECT *,ROW_NUMBER() OVER(ORDER BY score DESC,reached_micros,id,origin_server_id) AS place FROM scored
) SELECT CAST(id AS CHAR),name,place,CAST(score AS CHAR),origin_server_id
	FROM placed WHERE place<=100 OR (id=? AND origin_server_id=?) ORDER BY place`

const legionSums = `SELECT l.legion_id AS id,l.legion_name AS name,COALESCE(SUM(s.primary_power),0) AS score
	FROM legions l JOIN legion_members m ON m.server_id=l.server_id AND m.legion_id=l.legion_id
	JOIN players p ON p.server_id=m.server_id AND p.player_id=m.player_id
	LEFT JOIN leaderboard_player_power s ON s.origin_server_id=p.origin_server_id AND s.role_id=p.player_id
	WHERE l.server_id=? GROUP BY l.legion_id,l.legion_name HAVING score>0`

const legionRows = `WITH totals AS (` + legionSums + `),
	placed AS (SELECT totals.*,ROW_NUMBER() OVER(ORDER BY totals.score DESC,h.reached_micros,totals.id) AS place
	FROM totals JOIN leaderboard_reached h ON h.board='legion' AND h.scope_id=? AND h.entity_id=totals.id AND h.score=totals.score)
	SELECT CAST(id AS CHAR),name,place,CAST(score AS CHAR),0 FROM placed WHERE place<=100 OR id=? ORDER BY place`

func (s *Service) powerEntries(ctx context.Context, role model.Role, board string, legionID int64) ([]Entry, error) {
	if err := s.hydratePower(ctx, role.ServerID); err != nil {
		return nil, err
	}
	if board == Power {
		return s.readRows(ctx, powerRows, role.ServerID, role.RoleID, role.OriginServerID)
	}
	var rows []Entry
	err := dbtx.Within(ctx, s.db, func(tx context.Context) error {
		const observe = `INSERT IGNORE INTO leaderboard_reached(board,scope_id,entity_id,score,reached_micros)
			SELECT 'legion',?,id,score,? FROM (` + legionSums + `) totals`
		if _, err := dbtx.Queryer(tx, s.db).ExecContext(tx, observe, role.ServerID, s.now().UnixMicro(), role.ServerID); err != nil {
			return err
		}
		var err error
		rows, err = s.readRows(tx, legionRows, role.ServerID, role.ServerID, legionID)
		return err
	})
	return rows, err
}

func (s *Service) readRows(ctx context.Context, query string, args ...any) ([]Entry, error) {
	rows, err := dbtx.Queryer(ctx, s.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Entry, 0, entryLimit+1)
	for rows.Next() {
		var row Entry
		if err := rows.Scan(&row.ID, &row.Name, &row.Rank, &row.Score, &row.OriginServerID); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
