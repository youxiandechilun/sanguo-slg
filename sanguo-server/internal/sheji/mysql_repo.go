package sheji

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db  *sql.DB
	ids IDGenerator
}

func NewMySQLRepo(db *sql.DB, ids IDGenerator) *MySQLRepo { return &MySQLRepo{db: db, ids: ids} }

func (r *MySQLRepo) Within(ctx context.Context, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, fn)
}

func (r *MySQLRepo) Season(ctx context.Context, serverID int64, lock seasonLock) (int, error) {
	query := `SELECT week_key FROM sheji_seasons WHERE server_id=?`
	switch lock {
	case shareSeason:
		query += " FOR SHARE"
	case writeSeason:
		query += " FOR UPDATE"
	}
	var week int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, serverID).Scan(&week)
	return week, missing(err)
}

func (r *MySQLRepo) Init(ctx context.Context, serverID int64, week int, cities []cityRule) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	db := dbtx.Queryer(ctx, r.db)
	_, err = db.ExecContext(ctx, `INSERT INTO sheji_seasons(id,server_id,week_key) VALUES (?,?,?) ON DUPLICATE KEY UPDATE id=id`,
		id, serverID, week)
	if err != nil {
		return err
	}
	values := make([]any, 0, 4*len(cities))
	for _, c := range cities {
		values = append(values, serverID, c.ID, c.Tier, c.Score)
	}
	const row = "(?,?,?,?)"
	_, err = db.ExecContext(ctx, `INSERT INTO sheji_cities(server_id,city_id,tier,score_per_hour) VALUES `+
		strings.Repeat(row+",", len(cities)-1)+row+
		` AS incoming ON DUPLICATE KEY UPDATE tier=incoming.tier,score_per_hour=incoming.score_per_hour`, values...)
	return err
}

func (r *MySQLRepo) SetWeek(ctx context.Context, serverID int64, week int) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sheji_seasons SET week_key=? WHERE server_id=?`, week, serverID)
	return err
}

func (r *MySQLRepo) LockRole(ctx context.Context, role model.Role) error {
	var found int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT player_id FROM players
		WHERE server_id=? AND origin_server_id=? AND player_id=? FOR UPDATE`, role.ServerID, role.OriginServerID, role.RoleID).Scan(&found)
	return missing(err)
}

const cityColumns = `SELECT server_id,city_id,tier,owner_origin_server_id,owner_player_id,revision,occupied_at,shield_until,
	fatigue_start_at,last_paid_at,resource_remainder,score_remainder,score_per_hour,
	COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(defense_json,'$.squad_power[0]')) AS SIGNED),0),`
const citySelect = cityColumns + `defense_json FROM sheji_cities`

type scanner interface{ Scan(...any) error }

func readCity(row scanner) (City, error) {
	var city City
	var sid int64
	var base, owner sql.NullInt64
	var at, shield, fatigue, paid sql.NullTime
	var remainder, defense []byte
	err := row.Scan(&sid, &city.ID, &city.Tier, &base, &owner, &city.Version, &at, &shield, &fatigue, &paid, &remainder,
		&city.ScoreRemainder, &city.ScoreRate, &city.DefensePower, &defense)
	if err != nil {
		return city, missing(err)
	}
	if owner.Valid {
		city.Owner = model.Role{ServerID: sid, OriginServerID: base.Int64, RoleID: owner.Int64}
		city.Occupied, city.Shield, city.Fatigue, city.LastPaid = at.Time, shield.Time, fatigue.Time, paid.Time
	}
	if len(remainder) > 0 {
		if err := json.Unmarshal(remainder, &city.ResourceRemainder); err != nil {
			return city, err
		}
	}
	if len(defense) > 0 {
		var snapshot formation.Snapshot
		if err := json.Unmarshal(defense, &snapshot); err != nil {
			return city, err
		}
		city.Defense = &snapshot
	}
	return city, nil
}

func (r *MySQLRepo) Cities(ctx context.Context, serverID int64, lock bool) ([]City, error) {
	query := cityColumns + `NULL FROM sheji_cities WHERE server_id=? ORDER BY city_id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]City, 0, 100)
	for rows.Next() {
		city, err := readCity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, city)
	}
	return out, rows.Err()
}

func (r *MySQLRepo) City(ctx context.Context, serverID int64, city int, lock bool) (City, error) {
	query := citySelect + ` WHERE server_id=? AND city_id=?`
	if lock {
		query += " FOR UPDATE"
	}
	return readCity(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, serverID, city))
}

func (r *MySQLRepo) Owned(ctx context.Context, role model.Role) (City, error) {
	return readCity(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, citySelect+` WHERE server_id=? AND owner_player_id=? AND owner_origin_server_id=?`,
		role.ServerID, role.RoleID, role.OriginServerID))
}

func nullableTime(t time.Time) sql.NullTime { return sql.NullTime{Time: t.UTC(), Valid: !t.IsZero()} }

func (r *MySQLRepo) PutCity(ctx context.Context, serverID int64, city City) error {
	var remainder, defense sql.NullString
	base := sql.NullInt64{Int64: city.Owner.OriginServerID, Valid: city.Owner.RoleID != 0}
	owner := sql.NullInt64{Int64: city.Owner.RoleID, Valid: city.Owner.RoleID != 0}
	if owner.Valid {
		raw, err := json.Marshal(city.ResourceRemainder)
		if err != nil {
			return err
		}
		remainder = sql.NullString{String: string(raw), Valid: true}
		if city.Defense != nil {
			raw, err = json.Marshal(city.Defense)
			if err != nil {
				return err
			}
			defense = sql.NullString{String: string(raw), Valid: true}
		}
	}
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sheji_cities SET
		owner_origin_server_id=?,owner_player_id=?,revision=?,occupied_at=?,shield_until=?,fatigue_start_at=?,
		last_paid_at=?,resource_remainder=?,score_remainder=?,defense_json=? WHERE server_id=? AND city_id=?`,
		base, owner, city.Version, nullableTime(city.Occupied), nullableTime(city.Shield), nullableTime(city.Fatigue),
		nullableTime(city.LastPaid), remainder, city.ScoreRemainder, defense, serverID, city.ID)
	return err
}

func (r *MySQLRepo) ClearCities(ctx context.Context, serverID, rev int64) error {
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE sheji_cities SET owner_origin_server_id=NULL,owner_player_id=NULL,revision=?,
		occupied_at=NULL,shield_until=NULL,fatigue_start_at=NULL,last_paid_at=NULL,resource_remainder=NULL,score_remainder=0,
		defense_json=NULL WHERE server_id=?`, rev, serverID)
	return err
}

func (r *MySQLRepo) Orders(ctx context.Context, role model.Role) (Orders, error) {
	var orders Orders
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,quantity,resume_at_seconds,free_normal_used,tutorial_finished
		FROM sheji_orders WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).
		Scan(&orders.id, &orders.Quantity, &orders.ResumeAt, &orders.FreeNormalUsed, &orders.TutorialFinished)
	if errors.Is(err, sql.ErrNoRows) {
		return Orders{}, nil
	}
	return orders, err
}

func (r *MySQLRepo) PutOrders(ctx context.Context, role model.Role, orders Orders) error {
	db := dbtx.Queryer(ctx, r.db)
	if orders.id != 0 {
		_, err := db.ExecContext(ctx, `UPDATE sheji_orders SET server_id=?,quantity=?,resume_at_seconds=?,free_normal_used=?,tutorial_finished=?
			WHERE origin_server_id=? AND role_id=?`, role.ServerID, orders.Quantity, orders.ResumeAt, orders.FreeNormalUsed,
			orders.TutorialFinished, role.OriginServerID, role.RoleID)
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO sheji_orders (id,server_id,origin_server_id,role_id,quantity,resume_at_seconds,free_normal_used,
		tutorial_finished) VALUES (?,?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, orders.Quantity,
		orders.ResumeAt, orders.FreeNormalUsed, orders.TutorialFinished)
	return err
}

func (r *MySQLRepo) Receipt(ctx context.Context, role model.Role, key string) ([32]byte, Result, bool, error) {
	var fingerprint [32]byte
	var result Result
	var hash, raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint,result_json FROM sheji_receipts
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return fingerprint, result, false, nil
	}
	if err != nil {
		return fingerprint, result, false, err
	}
	copy(fingerprint[:], hash)
	err = json.Unmarshal(raw, &result)
	return fingerprint, result, err == nil, err
}

func (r *MySQLRepo) PutReceipt(ctx context.Context, role model.Role, key string, fingerprint [32]byte, result Result) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO sheji_receipts (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
		VALUES (?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, fingerprint[:], string(raw))
	return err
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
