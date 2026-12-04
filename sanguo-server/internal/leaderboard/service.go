package leaderboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/sandtable"
	"sanguo-server/internal/sheji"
)

type Service struct {
	db     *sql.DB
	cache  redisRanks
	teams  *formation.Service
	city   *sheji.Service
	mapper *sandtable.Service
	now    func() time.Time
}

func NewService(db *sql.DB, redis *redis.Client, teams *formation.Service, city *sheji.Service, mapper *sandtable.Service, now func() time.Time) *Service {
	if now == nil {
		now = clock.Now
	}
	return &Service{db: db, cache: redisRanks{redis}, teams: teams, city: city, mapper: mapper, now: now}
}

func (s *Service) Read(ctx context.Context, role model.Role, request Request) (Result, error) {
	if role.OriginServerID <= 0 || role.RoleID <= 0 || role.ServerID <= 0 || role.ServerID > math.MaxInt32 {
		return Result{}, ErrInvalid
	}
	now := s.now()
	board := Result{Board: request.Board, ServerID: role.ServerID, UpdatedAt: now.UTC(), Entries: []Entry{}}
	viewer, viewerOrigin := role.RoleID, role.OriginServerID
	var key string
	var load func() ([]Entry, error)
	switch request.Board {
	case Power, Legion:
		if request.Week != 0 {
			return Result{}, ErrInvalid
		}
		var legion int64
		key = cache.KeyRankPower(int32(role.ServerID))
		if request.Board == Legion {
			key = cache.KeyRankLegion(int32(role.ServerID))
			err := s.db.QueryRowContext(ctx, `SELECT legion_id FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?`,
				role.ServerID, role.OriginServerID, role.RoleID).Scan(&legion)
			if err != nil {
				return Result{}, err
			}
			viewer, viewerOrigin = legion, 0
		}
		load = func() ([]Entry, error) { return s.powerEntries(ctx, role, request.Board, legion) }
	case Sheji, Sandtable:
		current := clock.WeekStart(now)
		start := current
		if request.Week != 0 {
			selected, err := time.ParseInLocation("20060102", strconv.Itoa(request.Week), clock.Location())
			if err != nil || selected.Weekday() != time.Monday || selected.After(current) {
				return Result{}, ErrInvalid
			}
			start = selected
		}
		week := start.Format("20060102")
		board.Week, _ = strconv.Atoi(week)
		if request.Board == Sheji {
			end := start.AddDate(0, 0, 7)
			board.StartsAt, board.EndsAt, board.Frozen = &start, &end, start.Before(current)
			key = cache.KeyRankShejiWeekly(int32(role.ServerID), week)
			load = func() ([]Entry, error) { return s.shejiEntries(ctx, role, board.Week) }
			break
		}
		scope, err := s.mapper.ResolveLeaderboard(ctx, role, now, start)
		if err != nil {
			return Result{}, err
		}
		board.StartsAt, board.EndsAt = &scope.Start, &scope.End
		board.ServerID, board.Shard, board.LockedReason = scope.Key.Server, scope.Key.Number, scope.LockedReason
		if board.LockedReason != "" {
			return board, nil
		}
		key = cache.KeyRankSandtable(int32(scope.Key.Server), int64(board.Week)) + ":shard:" + strconv.Itoa(board.Shard)
		load = func() ([]Entry, error) {
			rows, frozen, err := s.mapper.LeaderboardRows(ctx, scope, role)
			board.Frozen = frozen
			out := make([]Entry, 0, len(rows))
			for _, row := range rows {
				out = append(out, Entry{
					ID: strconv.FormatInt(row.RoleID, 10), Name: row.Name, Rank: row.Rank,
					Score: strconv.FormatInt(row.Score, 10), OriginServerID: row.OriginServerID,
				})
			}
			return out, err
		}
	default:
		return Result{}, ErrInvalid
	}
	if cached, ok := s.cache.read(ctx, key); ok && sameScope(cached, board) &&
		!(board.Board == Sandtable && !cached.Frozen && !now.Before(*board.EndsAt)) {
		cached.Mine = ownEntry(cached.Entries, viewer, viewerOrigin)
		if cached.Mine != nil || viewer == 0 || len(cached.Entries) < entryLimit || board.Board == Sandtable {
			return cached, nil
		}
	}
	rows, err := load()
	if err != nil {
		return Result{}, err
	}
	board.Mine = ownEntry(rows, viewer, viewerOrigin)
	for _, row := range rows {
		if row.Rank <= entryLimit {
			board.Entries = append(board.Entries, row)
		}
	}
	s.cache.write(ctx, key, board)
	return board, nil
}

func sameScope(a, b Result) bool {
	return a.Board == b.Board && a.ServerID == b.ServerID && a.Week == b.Week && a.Shard == b.Shard && !a.UpdatedAt.IsZero() &&
		(b.Board != Sheji || a.Frozen == b.Frozen)
}

func ownEntry(rows []Entry, id, origin int64) *Entry {
	key := strconv.FormatInt(id, 10)
	for i := range rows {
		if rows[i].ID == key && rows[i].OriginServerID == origin {
			copy := rows[i]
			return &copy
		}
	}
	return nil
}

func (s *Service) shejiEntries(ctx context.Context, role model.Role, week int) ([]Entry, error) {
	ranks, err := s.city.Leaderboard(ctx, role, week)
	if err != nil {
		return nil, err
	}
	positions := ranks.Rankings
	if ranks.Mine != nil && ranks.Mine.Rank > entryLimit {
		positions = append(positions, *ranks.Mine)
	}
	if len(positions) == 0 {
		return []Entry{}, nil
	}
	identities := make([]model.Role, 0, len(positions))
	for _, row := range positions {
		identities = append(identities, row.Role)
	}
	encoded, err := json.Marshal(identities)
	if err != nil {
		return nil, err
	}
	const names = `SELECT k.origin,k.role_id,COALESCE(p.nickname,c.nickname,'')
		FROM JSON_TABLE(?,'$[*]' COLUMNS(origin INT PATH '$.origin_server_id', role_id BIGINT PATH '$.role_id')) AS k
		LEFT JOIN players p ON p.origin_server_id=k.origin AND p.player_id=k.role_id
		LEFT JOIN merge_cold_players c ON c.origin_server_id=k.origin AND c.player_id=k.role_id`
	rows, err := s.db.QueryContext(ctx, names, string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type identity struct{ origin, id int64 }
	index := make(map[identity]string, len(positions))
	for rows.Next() {
		var who identity
		var name string
		if err := rows.Scan(&who.origin, &who.id, &name); err != nil {
			return nil, err
		}
		index[who] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(positions))
	for _, row := range positions {
		out = append(out, Entry{
			ID: strconv.FormatInt(row.Role.RoleID, 10), Name: index[identity{row.Role.OriginServerID, row.Role.RoleID}], Rank: row.Rank,
			Score: strconv.FormatInt(row.Score, 10), OriginServerID: row.Role.OriginServerID,
		})
	}
	return out, nil
}
