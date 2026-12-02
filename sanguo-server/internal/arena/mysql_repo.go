package arena

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo { return &MySQLRepo{db: db, ids: ids} }

func (r *MySQLRepo) Within(ctx context.Context, run func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, run)
}

func (r *MySQLRepo) LockRole(ctx context.Context, role model.Role) error {
	const q = `SELECT player_id FROM players WHERE player_id=? AND server_id=? AND origin_server_id=? FOR UPDATE`
	var id int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, q, role.RoleID, role.ServerID, role.OriginServerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (r *MySQLRepo) LockLadder(ctx context.Context, server, startingAt int64) (Ladder, bool, error) {
	db := dbtx.Queryer(ctx, r.db)
	if startingAt > 0 {
		const insert = `INSERT INTO arena_ladders (server_id,started_ms) VALUES (?,?) ON DUPLICATE KEY UPDATE server_id=server_id`
		if _, err := db.ExecContext(ctx, insert, server, startingAt); err != nil {
			return Ladder{}, false, err
		}
	}
	var ladder Ladder
	const query = `SELECT tail_rank,started_ms FROM arena_ladders WHERE server_id=? FOR UPDATE`
	err := db.QueryRowContext(ctx, query, server).Scan(&ladder.Tail, &ladder.StartedMS)
	if errors.Is(err, sql.ErrNoRows) {
		return ladder, false, nil
	}
	return ladder, err == nil, err
}

func (r *MySQLRepo) SetTail(ctx context.Context, server int64, rank int) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE arena_ladders SET tail_rank=? WHERE server_id=?`, rank, server)
	return err
}

const arenaSeatColumns = `a.id,a.server_id,a.origin_server_id,a.role_id,a.seat_rank,a.best_rank,a.revision,a.attempt_day,a.used_attempts,a.next_refresh_ms`

func scanSeat(row interface{ Scan(...any) error }) (Seat, error) {
	var s Seat
	err := row.Scan(&s.ID, &s.ServerID, &s.OriginServerID, &s.RoleID, &s.Rank, &s.Best, &s.Revision, &s.Day, &s.Used, &s.NextRefresh)
	return s, err
}

func (r *MySQLRepo) FindSeat(ctx context.Context, server, role int64) (Seat, bool, error) {
	const q = `SELECT ` + arenaSeatColumns + ` FROM arena_seats a
JOIN players p ON p.player_id=a.role_id AND p.origin_server_id=a.origin_server_id AND p.server_id=a.server_id
WHERE a.server_id=? AND a.role_id=?`
	s, err := scanSeat(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, q, server, role))
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	return s, err == nil, err
}

func (r *MySQLRepo) InsertSeat(ctx context.Context, s Seat) error {
	const q = `INSERT INTO arena_seats
(id,server_id,origin_server_id,role_id,seat_rank,best_rank,revision,attempt_day,used_attempts,next_refresh_ms)
VALUES (?,?,?,?,?,?,?,?,?,?)`
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, id, s.ServerID, s.OriginServerID, s.RoleID, s.Rank, s.Best, s.Revision, s.Day, s.Used, s.NextRefresh)
	return err
}

func (r *MySQLRepo) SaveSeat(ctx context.Context, s Seat) error {
	const q = `UPDATE arena_seats SET seat_rank=?,best_rank=?,revision=?,attempt_day=?,used_attempts=?,next_refresh_ms=? WHERE id=?`
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, s.Rank, s.Best, s.Revision, s.Day, s.Used, s.NextRefresh, s.ID)
	return err
}

func (r *MySQLRepo) SwapSeats(ctx context.Context, challenger, defender Seat) error {
	const q = `UPDATE arena_seats SET seat_rank=? WHERE id=?`
	if _, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, -challenger.Rank, challenger.ID); err != nil {
		return err
	}
	if err := r.SaveSeat(ctx, defender); err != nil {
		return err
	}
	return r.SaveSeat(ctx, challenger)
}

func (r *MySQLRepo) SeatsByRank(ctx context.Context, server int64, ranks []int) ([]Seat, error) {
	if len(ranks) == 0 {
		return nil, nil
	}
	query := `SELECT ` + arenaSeatColumns + ` FROM arena_seats a
JOIN players p ON p.player_id=a.role_id AND p.origin_server_id=a.origin_server_id AND p.server_id=a.server_id
WHERE a.server_id=? AND a.seat_rank IN (` +
		strings.Repeat("?,", len(ranks)-1) + "?)"
	args := make([]any, 1, len(ranks)+1)
	args[0] = server
	for _, x := range ranks {
		args = append(args, x)
	}
	return r.querySeats(ctx, query, args...)
}

func (r *MySQLRepo) TopSeats(ctx context.Context, server int64, limit int) ([]Seat, error) {
	const q = `SELECT ` + arenaSeatColumns + ` FROM arena_seats a
JOIN players p ON p.player_id=a.role_id AND p.origin_server_id=a.origin_server_id AND p.server_id=a.server_id
WHERE a.server_id=? AND a.seat_rank BETWEEN 1 AND ? ORDER BY a.seat_rank LIMIT ?`
	return r.querySeats(ctx, q, server, limit, limit)
}

func (r *MySQLRepo) querySeats(ctx context.Context, query string, args ...any) ([]Seat, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Seat
	for rows.Next() {
		s, err := scanSeat(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) FindReceipt(ctx context.Context, role model.Role, key string) ([32]byte, Result, bool, error) {
	const q = `SELECT fingerprint,result_json FROM arena_receipts WHERE origin_server_id=? AND role_id=? AND request_id=?`
	var hash [32]byte
	var dig, raw []byte
	var out Result
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, q, role.OriginServerID, role.RoleID, key).Scan(&dig, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return hash, out, false, nil
	}
	if err != nil {
		return hash, out, false, err
	}
	if len(dig) != len(hash) {
		return hash, out, false, fmt.Errorf("invalid stored Arena receipt fingerprint")
	}
	copy(hash[:], dig)
	err = json.Unmarshal(raw, &out)
	return hash, out, err == nil, err
}

func (r *MySQLRepo) SaveReceipt(ctx context.Context, role model.Role, key string, hash [32]byte, value Result) error {
	const q = `INSERT INTO arena_receipts (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
VALUES (?,?,?,?,?,?,?)`
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	out, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, id, role.ServerID, role.OriginServerID, role.RoleID, key, hash[:], string(out))
	return err
}

func (r *MySQLRepo) LatestDay(ctx context.Context, server int64) (int, error) {
	const q = `SELECT COALESCE(MAX(game_day),0) FROM arena_days WHERE server_id=?`
	var day int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, q, server).Scan(&day)
	return day, err
}

func (r *MySQLRepo) SaveDay(ctx context.Context, server int64, day DayRow) error {
	const q = `INSERT INTO arena_days (id,server_id,game_day,snapshot_json) VALUES (?,?,?,?)`
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(day.Rewards)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, id, server, day.Day, string(data))
	return err
}

func (r *MySQLRepo) PendingDays(ctx context.Context, server int64, limit int) ([]DayRow, error) {
	const q = `SELECT game_day,snapshot_json FROM arena_days WHERE server_id=? AND delivered=FALSE ORDER BY game_day LIMIT ?`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, q, server, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DayRow
	for rows.Next() {
		var day DayRow
		var data []byte
		if err := rows.Scan(&day.Day, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &day.Rewards); err != nil {
			return nil, err
		}
		out = append(out, day)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) MarkDelivered(ctx context.Context, server int64, day int) error {
	const q = `UPDATE arena_days SET delivered=TRUE WHERE server_id=? AND game_day=? AND delivered=FALSE`
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, q, server, day)
	return err
}
