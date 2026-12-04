package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"time"

	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type dailyBI struct {
	OriginServerID    int64               `json:"origin_server_id"`
	Day               string              `json:"day"`
	TimeZone          string              `json:"time_zone"`
	AsOfUTC           time.Time           `json:"as_of_utc"`
	DayComplete       bool                `json:"day_complete"`
	ActiveRoles       int64               `json:"active_roles"`
	CreatedRoles      int64               `json:"created_roles"`
	ReturnedDay1      *int64              `json:"returned_day_1"`
	ReturnedDay7      *int64              `json:"returned_day_7"`
	PaidOrders        int64               `json:"paid_orders"`
	PayingRoles       int64               `json:"paying_roles"`
	GrossPaidFen      string              `json:"gross_paid_fen"`
	RefundedOrders    int64               `json:"refunded_orders"`
	RefundedFen       string              `json:"refunded_fen"`
	NetPaidFen        string              `json:"net_paid_fen"`
	GrowthOperations  int64               `json:"growth_operations"`
	GrowthUpgrades    []growthCount       `json:"growth_upgrades"`
	GrowthItemCosts   []growthItemCost    `json:"growth_item_costs"`
	TutorialSteps     []tutorialCounts    `json:"ftue_steps"`
	AccountLevelUps   []accountLevels     `json:"account_level_ups"`
	FirstOccupations  []cityOccupation    `json:"first_sheji_occupations"`
	RechargeRankMoves []rechargeRankCount `json:"recharge_rank_changes"`
	ChatReviews       chatReviewCounts    `json:"chat_reviews"`
	CampaignClears    []campaignCount     `json:"campaign_first_clears"`
	RecruitDraws      []recruitCount      `json:"recruit_draws"`
	AssetFlows        []assetFlow         `json:"asset_flows"`
}

type chatReviewCounts struct {
	Opened  int64 `json:"opened"`
	Decided int64 `json:"decided"`
}

type campaignCount struct {
	Stage        int    `json:"stage_id"`
	Stars        int    `json:"stars"`
	Clears       int64  `json:"count"`
	ElapsedTicks string `json:"elapsed_ticks_total"`
	Casualties   string `json:"casualties_total"`
}

type recruitCount struct {
	Hall        string `json:"hall_id"`
	Quality     string `json:"quality"`
	Draws       int64  `json:"count"`
	PityTracked int64  `json:"pity_tracked_count"`
	PityHits    int64  `json:"pity_hit_count"`
}

type growthCount struct {
	ModuleID   int   `json:"module_id"`
	TargetRank int   `json:"target_rank"`
	Count      int64 `json:"count"`
}

type growthItemCost struct {
	ModuleID   int    `json:"module_id"`
	TargetRank int    `json:"target_rank"`
	Asset      string `json:"item_id"`
	Quantity   string `json:"quantity"`
}

type tutorialCounts struct {
	Step       string `json:"step_id"`
	Completed  int64  `json:"completed"`
	Seconds    string `json:"elapsed_seconds_total"`
	MinSeconds int64  `json:"elapsed_seconds_min"`
	MaxSeconds int64  `json:"elapsed_seconds_max"`
}

type accountLevels struct {
	Level int   `json:"level"`
	Count int64 `json:"count"`
}

type cityOccupation struct {
	CityID int   `json:"city_id"`
	Count  int64 `json:"count"`
}

type rechargeRankCount struct {
	Board string `json:"board"`
	Rank  int    `json:"rank"`
	Moves int64  `json:"count"`
	Jade  string `json:"jade_score_sum"`
}

type assetFlow struct {
	Asset   string `json:"item_id"`
	Scope   string `json:"balance_scope"`
	Changes int64  `json:"line_count"`
	In      string `json:"quantity_in"`
	Out     string `json:"quantity_out"`
	Net     string `json:"quantity_delta"`
}

func BIRoute(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			OriginServerID int64  `json:"origin_server_id"`
			Day            string `json:"day"`
		}
		if !gamehttp.Decode(w, r, &input) {
			return
		}
		now := clock.Now()
		day, err := time.ParseInLocation(time.DateOnly, input.Day, clock.Location())
		if err != nil || day.Year() < 2000 || day.After(clock.DayStart(now)) || input.OriginServerID <= 0 || input.OriginServerID > math.MaxInt32 {
			response.Fail(w, http.StatusBadRequest, 40098, "请输入有效原区和上海业务日 YYYY-MM-DD")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		summary, err := readDailyBI(ctx, db, input.OriginServerID, day, now)
		if errors.Is(err, sql.ErrNoRows) {
			response.Fail(w, http.StatusNotFound, 40498, "原区不存在")
			return
		}
		if err != nil {
			slog.ErrorContext(ctx, "read daily BI", "err", err)
			response.Fail(w, http.StatusServiceUnavailable, 50398, "BI 数据暂不可用")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		response.OK(w, summary)
	}
}

func readDailyBI(ctx context.Context, db *sql.DB, origin int64, day, now time.Time) (dailyBI, error) {
	end := day.AddDate(0, 0, 1)
	out := dailyBI{OriginServerID: origin, Day: day.Format(time.DateOnly), TimeZone: day.Location().String(),
		AsOfUTC: now.UTC(), DayComplete: !end.After(now), GrowthUpgrades: []growthCount{}, GrowthItemCosts: []growthItemCost{},
		TutorialSteps: []tutorialCounts{}, AccountLevelUps: []accountLevels{}, FirstOccupations: []cityOccupation{}, RechargeRankMoves: []rechargeRankCount{},
		CampaignClears: []campaignCount{}, RecruitDraws: []recruitCount{}, AssetFlows: []assetFlow{}}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var region int64
	if err := tx.QueryRowContext(ctx, `SELECT server_id FROM game_servers WHERE server_id=?`, origin).Scan(&region); err != nil {
		return out, err
	}
	if err := out.readActivity(ctx, tx, day, end, now); err != nil {
		return out, fmt.Errorf("role activity: %v", err)
	}
	if err := out.readPayments(ctx, tx, day, end); err != nil {
		return out, fmt.Errorf("order settlement: %v", err)
	}
	start, stop := day.UTC(), end.UTC()
	if err := out.readGrowth(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("growth receipts: %v", err)
	}
	if err := out.readTutorial(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("tutorial duration: %v", err)
	}
	if err := out.readRoleEvents(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("role BI events: %v", err)
	}
	if err := out.readRechargeRanks(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("recharge-rank changes: %v", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM game_chat_reviews WHERE origin_server_id=? AND created_at>=? AND created_at<?),
		(SELECT COUNT(*) FROM game_chat_reviews WHERE origin_server_id=? AND reviewed_at>=? AND reviewed_at<?)`,
		origin, start, stop, origin, start, stop).Scan(&out.ChatReviews.Opened, &out.ChatReviews.Decided); err != nil {
		return out, fmt.Errorf("chat review totals: %v", err)
	}
	if err := out.readCampaign(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("campaign receipts: %v", err)
	}
	if err := out.readRecruit(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("recruit receipts: %v", err)
	}
	if err := out.readAssets(ctx, tx, start, stop); err != nil {
		return out, fmt.Errorf("asset ledger: %v", err)
	}
	return out, tx.Commit()
}

func dayKey(day time.Time) int {
	year, month, date := day.Date()
	return year*10000 + int(month)*100 + date
}

func (out *dailyBI) readActivity(ctx context.Context, tx *sql.Tx, day, end, now time.Time) error {
	origin := out.OriginServerID
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_role_activity_days WHERE origin_server_id=? AND day_key=?`, origin, dayKey(day)).Scan(&out.ActiveRoles); err != nil {
		return err
	}
	const cohort = `SELECT player_id FROM players WHERE origin_server_id=? AND created_at>=? AND created_at<?
	 UNION ALL SELECT player_id FROM merge_cold_players WHERE origin_server_id=? AND created_at>=? AND created_at<?`
	day1, day7 := day.AddDate(0, 0, 1), day.AddDate(0, 0, 7)
	const query = `WITH cohort AS (` + cohort + `) SELECT COUNT(*), COUNT(one.role_id), COUNT(seven.role_id)
	 FROM cohort AS c
	 LEFT JOIN game_role_activity_days AS one ON one.origin_server_id=? AND one.role_id=c.player_id AND one.day_key=?
	 LEFT JOIN game_role_activity_days AS seven ON seven.origin_server_id=? AND seven.role_id=c.player_id AND seven.day_key=?`
	start, stop := day.UTC(), end.UTC()
	var returned1, returned7 int64
	if err := tx.QueryRowContext(ctx, query, origin, start, stop, origin, start, stop, origin, dayKey(day1), origin, dayKey(day7)).
		Scan(&out.CreatedRoles, &returned1, &returned7); err != nil {
		return err
	}
	if !day1.AddDate(0, 0, 1).After(now) {
		out.ReturnedDay1 = &returned1
	}
	if !day7.AddDate(0, 0, 1).After(now) {
		out.ReturnedDay7 = &returned7
	}
	return nil
}

func (out *dailyBI) readPayments(ctx context.Context, tx *sql.Tx, day, end time.Time) error {
	const query = `WITH paid AS (
	 SELECT COUNT(*) AS orders, COUNT(DISTINCT role_id) AS roles, COALESCE(SUM(paid_fen),0) AS fen
	 FROM commercial_orders WHERE origin_server_id=? AND paid_micros>=? AND paid_micros<? AND posted_micros>0
	 ), refunds AS (
	 SELECT COUNT(*) AS orders, COALESCE(SUM(paid_fen),0) AS fen FROM commercial_orders
	 WHERE origin_server_id=? AND refund_event_micros>=? AND refund_event_micros<? AND refund_micros>0 AND posted_micros>0
	 ) SELECT paid.orders, paid.roles, paid.fen, refunds.orders, refunds.fen, paid.fen-refunds.fen FROM paid CROSS JOIN refunds`
	origin, from, to := out.OriginServerID, day.UnixMicro(), end.UnixMicro()
	return tx.QueryRowContext(ctx, query, origin, from, to, origin, from, to).
		Scan(&out.PaidOrders, &out.PayingRoles, &out.GrossPaidFen, &out.RefundedOrders, &out.RefundedFen, &out.NetPaidFen)
}

func (out *dailyBI) readCampaign(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `SELECT battle.stage, battle.stars, COUNT(*), SUM(battle.ticks),
	 SUM((SELECT COUNT(*) FROM JSON_TABLE(p.result_json, '$.replay.final_units[*]' COLUMNS(side INT PATH '$.side', hp BIGINT PATH '$.hp')) AS unit
	 WHERE unit.side=0 AND unit.hp<=0))
	 FROM pve_receipts AS p JOIN JSON_TABLE(p.result_json, '$' COLUMNS(
	 stage INT PATH '$.data.stage', stars INT PATH '$.data.stars', ticks INT PATH '$.replay.total_ticks', first_clear VARCHAR(5) PATH '$.data.first_clear')) AS battle
	 WHERE p.origin_server_id=? AND p.mode='campaign' AND p.created_at>=? AND p.created_at<?
	 AND battle.first_clear='true' AND battle.stars BETWEEN 1 AND 3 AND battle.ticks IS NOT NULL
	 GROUP BY battle.stage,battle.stars ORDER BY battle.stage,battle.stars`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b campaignCount
		if err := rows.Scan(&b.Stage, &b.Stars, &b.Clears, &b.ElapsedTicks, &b.Casualties); err != nil {
			return err
		}
		out.CampaignClears = append(out.CampaignClears, b)
	}
	return rows.Err()
}

func (out *dailyBI) readRecruit(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `WITH draws AS (
	 SELECT r.hall_id,d.quality,JSON_UNQUOTE(JSON_EXTRACT(r.result_json,CONCAT('$.pity_hits[',d.draw_index-1,']'))) AS pity_hit
	 FROM recruit_receipts AS r
	 JOIN JSON_TABLE(r.result_json,'$.draw.results[*]' COLUMNS(draw_index FOR ORDINALITY, quality VARCHAR(12) PATH '$.quality')) AS d
	 WHERE r.origin_server_id=? AND r.request_scope='public' AND r.created_at>=? AND r.created_at<?
	 AND r.hall_id IS NOT NULL AND d.quality IS NOT NULL AND BINARY JSON_UNQUOTE(JSON_EXTRACT(r.result_json,'$.draw.request_id'))=r.request_id
	 ) SELECT hall_id,quality,COUNT(*),COUNT(pity_hit),COALESCE(SUM(pity_hit='true'),0)
	 FROM draws GROUP BY hall_id,quality ORDER BY hall_id,quality`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d recruitCount
		if err := rows.Scan(&d.Hall, &d.Quality, &d.Draws, &d.PityTracked, &d.PityHits); err != nil {
			return err
		}
		out.RecruitDraws = append(out.RecruitDraws, d)
	}
	return rows.Err()
}

const growthRange = ` FROM growth_operation_receipts AS r
	 JOIN JSON_TABLE(r.result_json,'$.bi_upgrade' COLUMNS(module_id INT PATH '$.module_id',target_rank INT PATH '$.target_rank')) AS rank_change `

const growthWhere = ` WHERE r.origin_server_id=? AND r.created_at>=? AND r.created_at<? AND rank_change.module_id>0 AND rank_change.target_rank>0 `

func (out *dailyBI) readGrowth(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	origin := out.OriginServerID
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM growth_operation_receipts WHERE origin_server_id=? AND created_at>=? AND created_at<?`,
		origin, from, to).Scan(&out.GrowthOperations); err != nil {
		return err
	}
	const query = `SELECT rank_change.module_id,rank_change.target_rank,COUNT(*)` + growthRange + growthWhere +
		`GROUP BY rank_change.module_id,rank_change.target_rank ORDER BY rank_change.module_id,rank_change.target_rank`
	rows, err := tx.QueryContext(ctx, query, origin, from, to)
	if err != nil {
		return err
	}
	for rows.Next() {
		var g growthCount
		if err := rows.Scan(&g.ModuleID, &g.TargetRank, &g.Count); err != nil {
			rows.Close()
			return err
		}
		out.GrowthUpgrades = append(out.GrowthUpgrades, g)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	const costs = `SELECT rank_change.module_id,rank_change.target_rank,delta.item_id,SUM(-CAST(delta.quantity AS DECIMAL(30,0)))` + growthRange +
		`JOIN JSON_TABLE(r.result_json,'$.changes[*]' COLUMNS(item_id VARCHAR(64) PATH '$.item_id', quantity BIGINT PATH '$.quantity')) AS delta` +
		growthWhere + `AND delta.quantity<0 GROUP BY rank_change.module_id,rank_change.target_rank,delta.item_id ORDER BY rank_change.module_id,rank_change.target_rank,delta.item_id`
	rows, err = tx.QueryContext(ctx, costs, origin, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var line growthItemCost
		if err := rows.Scan(&line.ModuleID, &line.TargetRank, &line.Asset, &line.Quantity); err != nil {
			return err
		}
		out.GrowthItemCosts = append(out.GrowthItemCosts, line)
	}
	return rows.Err()
}

func (out *dailyBI) readAssets(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `SELECT currency_type,balance_scope,COUNT(*),SUM(GREATEST(CAST(delta AS DECIMAL(30,0)),0)),
	 SUM(GREATEST(-CAST(delta AS DECIMAL(30,0)),0)),SUM(delta) FROM currency_ledger
	 WHERE origin_server_id=? AND created_at>=? AND created_at<? GROUP BY currency_type,balance_scope ORDER BY currency_type,balance_scope`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a assetFlow
		if err := rows.Scan(&a.Asset, &a.Scope, &a.Changes, &a.In, &a.Out, &a.Net); err != nil {
			return err
		}
		out.AssetFlows = append(out.AssetFlows, a)
	}
	return rows.Err()
}

func (out *dailyBI) readTutorial(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `WITH completions AS (
	 SELECT step_id,TIMESTAMPDIFF(SECOND,started_at,completed_at) AS elapsed
	 FROM game_bi_ftue_steps WHERE origin_server_id=? AND completed_at>=? AND completed_at<?)
	 SELECT step_id,COUNT(*),SUM(elapsed),MIN(elapsed),MAX(elapsed) FROM completions GROUP BY step_id ORDER BY step_id`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var step tutorialCounts
		if err := rows.Scan(&step.Step, &step.Completed, &step.Seconds, &step.MinSeconds, &step.MaxSeconds); err != nil {
			return err
		}
		out.TutorialSteps = append(out.TutorialSteps, step)
	}
	return rows.Err()
}

func (out *dailyBI) readRoleEvents(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `SELECT event_kind,fact_value,COUNT(*) FROM game_bi_role_events WHERE origin_server_id=? AND occurred_at>=? AND occurred_at<?
	 GROUP BY event_kind,fact_value ORDER BY event_kind,fact_value`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var value int
		var count int64
		if err := rows.Scan(&kind, &value, &count); err != nil {
			return err
		}
		switch kind {
		case "account_level_up":
			out.AccountLevelUps = append(out.AccountLevelUps, accountLevels{Level: value, Count: count})
		case "first_sheji_occupy":
			out.FirstOccupations = append(out.FirstOccupations, cityOccupation{CityID: value, Count: count})
		}
	}
	return rows.Err()
}

func (out *dailyBI) readRechargeRanks(ctx context.Context, tx *sql.Tx, from, to time.Time) error {
	const query = `SELECT board,position,COUNT(*),SUM(total_jade) FROM game_bi_recharge_rank_changes
	 WHERE origin_server_id=? AND occurred_at>=? AND occurred_at<? GROUP BY board,position ORDER BY board,position`
	rows, err := tx.QueryContext(ctx, query, out.OriginServerID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var change rechargeRankCount
		if err := rows.Scan(&change.Board, &change.Rank, &change.Moves, &change.Jade); err != nil {
			return err
		}
		out.RechargeRankMoves = append(out.RechargeRankMoves, change)
	}
	return rows.Err()
}
