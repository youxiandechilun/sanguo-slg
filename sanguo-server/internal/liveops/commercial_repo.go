package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type CommercialRepo struct {
	db  *sql.DB
	ids CommercialIDGenerator
}

func NewCommercialRepo(db *sql.DB, ids CommercialIDGenerator) *CommercialRepo {
	return &CommercialRepo{db: db, ids: ids}
}
func (r *CommercialRepo) Within(ctx context.Context, run func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, run)
}

func (r *CommercialRepo) LockRole(ctx context.Context, role model.Role) error {
	var state int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT (SELECT g.status FROM game_servers g WHERE g.server_id=p.server_id)
FROM players p WHERE p.server_id=? AND p.origin_server_id=? AND p.player_id=? FOR UPDATE`, role.ServerID, role.OriginServerID, role.RoleID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCommercialMissing
	}
	if err == nil && state != 1 && state != 4 {
		return ErrCommercialMaintenance
	}
	return err
}
func (r *CommercialRepo) CurrentRole(ctx context.Context, origin, id int64) (model.Role, error) {
	var role model.Role
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT server_id,origin_server_id,player_id FROM players
WHERE origin_server_id=? AND player_id=?`, origin, id).Scan(&role.ServerID, &role.OriginServerID, &role.RoleID)
	if errors.Is(err, sql.ErrNoRows) {
		return role, ErrCommercialMissing
	}
	return role, err
}
func (r *CommercialRepo) Profile(ctx context.Context, role model.Role) (commercialProfile, error) {
	var p commercialProfile
	var data []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT state_json FROM commercial_profiles WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	return p, err
}
func (r *CommercialRepo) SaveProfile(ctx context.Context, role model.Role, p commercialProfile) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO commercial_profiles (id,server_id,origin_server_id,role_id,state_json)
VALUES (?,?,?,?,?) ON DUPLICATE KEY UPDATE server_id=VALUES(server_id),state_json=VALUES(state_json)`, id, role.ServerID, role.OriginServerID, role.RoleID, string(data))
	return err
}

const paidColumns = `server_id,origin_server_id,role_id,channel,order_id,sku_id,paid_fen,paid_score,paid_micros,posted_micros,refund_micros,refund_event_micros,delivered_json`

func scanPayment(row interface{ Scan(...any) error }) (paymentRow, error) {
	var p paymentRow
	var data []byte
	err := row.Scan(&p.Role.ServerID, &p.Role.OriginServerID, &p.Role.RoleID, &p.Channel, &p.Order, &p.SKU, &p.PaidFen, &p.Score, &p.PaidMicros,
		&p.PostedMicros, &p.RefundMicros, &p.RefundEventMicros, &data)
	if err != nil {
		return p, err
	}
	var outcome orderFulfillment
	err = json.Unmarshal(data, &outcome)
	p.Delivered, p.Repaid = outcome.Delivered, outcome.Repaid
	return p, err
}
func (r *CommercialRepo) Order(ctx context.Context, channel, order string) (paymentRow, bool, error) {
	p, err := scanPayment(dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT `+paidColumns+` FROM commercial_orders WHERE channel=? AND order_id=?`, channel, order))
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}
func (r *CommercialRepo) InsertOrder(ctx context.Context, p paymentRow) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(orderFulfillment{Delivered: p.Delivered, Repaid: p.Repaid})
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO commercial_orders
(id,server_id,origin_server_id,role_id,channel,order_id,sku_id,paid_fen,paid_score,paid_micros,posted_micros,delivered_json)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, id, p.Role.ServerID, p.Role.OriginServerID, p.Role.RoleID, p.Channel, p.Order, p.SKU, p.PaidFen, p.Score,
		p.PaidMicros, p.PostedMicros, string(data))
	return err
}
func (r *CommercialRepo) RefundOrder(ctx context.Context, p paymentRow) error {
	res, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE commercial_orders SET refund_micros=?,refund_event_micros=?
WHERE channel=? AND order_id=? AND refund_micros=0`, p.RefundMicros, p.RefundEventMicros, p.Channel, p.Order)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCommercialConflict
	}
	return nil
}
func (r *CommercialRepo) CardOrders(ctx context.Context, role model.Role) ([]paymentRow, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT `+paidColumns+` FROM commercial_orders
WHERE origin_server_id=? AND role_id=? AND sku_id IN ('silver_card','supreme_card') AND refund_micros=0 ORDER BY paid_micros,id`,
		role.OriginServerID, role.RoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []paymentRow
	for rows.Next() {
		row, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
func (r *CommercialRepo) PaidEntitlements(ctx context.Context, role model.Role, start, end time.Time) (map[string]bool, error) {
	const query = `SELECT DISTINCT sku_id FROM commercial_orders
WHERE origin_server_id=? AND role_id=? AND refund_micros=0
AND (sku_id='growth_fund' OR (sku_id IN ('season_pass_base','season_pass_plus','season_pass_upgrade') AND paid_micros>=? AND paid_micros<?))`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, start.UnixMicro(), end.UnixMicro())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make(map[string]bool, 4)
	for rows.Next() {
		var sku string
		if err := rows.Scan(&sku); err != nil {
			return nil, err
		}
		items[sku] = true
	}
	return items, rows.Err()
}

func (r *CommercialRepo) RecentPaidDays(ctx context.Context, role model.Role, start, end time.Time) (map[string]int64, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT paid_fen,paid_micros FROM commercial_orders
WHERE origin_server_id=? AND role_id=? AND paid_micros>=? AND paid_micros<? AND refund_micros=0 ORDER BY paid_micros`,
		role.OriginServerID, role.RoleID, start.UnixMicro(), end.UnixMicro())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var fen, at int64
		if err := rows.Scan(&fen, &at); err != nil {
			return nil, err
		}
		out[commerceDay(time.UnixMicro(at))] += fen
	}
	return out, rows.Err()
}
func (r *CommercialRepo) FirstRechargeFollowups(ctx context.Context, server, after int64, limit int) ([]model.Role, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT p.server_id,p.origin_server_id,p.player_id FROM players p
JOIN commercial_profiles c ON c.origin_server_id=p.origin_server_id AND c.role_id=p.player_id
WHERE p.server_id=? AND p.player_id>? ORDER BY p.player_id LIMIT ?`, server, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Role
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ServerID, &role.OriginServerID, &role.RoleID); err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}
func (r *CommercialRepo) Bucket(ctx context.Context, role model.Role, period, key string) (int64, error) {
	var amount int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT amount FROM commercial_buckets
WHERE origin_server_id=? AND role_id=? AND period_key=? AND bucket_key=?`, role.OriginServerID, role.RoleID, period, key).Scan(&amount)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return amount, err
}
func (r *CommercialRepo) PutBucket(ctx context.Context, role model.Role, period, key string, amount int64) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO commercial_buckets (id,server_id,origin_server_id,role_id,period_key,bucket_key,amount)
VALUES (?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE server_id=VALUES(server_id),amount=VALUES(amount)`, id, role.ServerID, role.OriginServerID, role.RoleID, period, key, amount)
	return err
}
func (r *CommercialRepo) Buckets(ctx context.Context, role model.Role, period string) (map[string]int64, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT bucket_key,amount FROM commercial_buckets
WHERE origin_server_id=? AND role_id=? AND period_key=?`, role.OriginServerID, role.RoleID, period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var k string
		var a int64
		if err := rows.Scan(&k, &a); err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, rows.Err()
}
func (r *CommercialRepo) Receipt(ctx context.Context, role model.Role, key string) ([32]byte, CommercialResult, bool, error) {
	var hash [32]byte
	var out CommercialResult
	var raw, result []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint,result_json FROM commercial_commands
WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&raw, &result)
	if errors.Is(err, sql.ErrNoRows) {
		return hash, out, false, nil
	}
	if err != nil {
		return hash, out, false, err
	}
	if len(raw) != len(hash) {
		return hash, out, false, fmt.Errorf("invalid commercial receipt fingerprint")
	}
	copy(hash[:], raw)
	err = json.Unmarshal(result, &out)
	return hash, out, err == nil, err
}
func (r *CommercialRepo) SaveReceipt(ctx context.Context, role model.Role, key string, h [32]byte, result CommercialResult) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO commercial_commands (id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
VALUES (?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, h[:], string(data))
	return err
}
