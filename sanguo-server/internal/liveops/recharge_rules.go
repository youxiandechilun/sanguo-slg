package liveops

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

const (
	openRecharge   = "open_server_recharge_rank"
	weeklyRecharge = "weekly_recharge_rank"
	weeklySpending = "weekly_consumption_rank"
	mergedRecharge = "merge_server_emperor_rank"
	paidMetric     = "paid_jade_equivalent"
	spentMetric    = "spent_gold_net"
)

type rankGrant struct {
	Min    int               `json:"rank_min"`
	Max    int               `json:"rank_max"`
	Score  int64             `json:"min_score"`
	Items  []inventory.Delta `json:"grants"`
	Slot   int               `json:"featured_slot"`
	Copies int64             `json:"featured_copies"`
}

type rechargeBoard struct {
	ID       string `json:"event_id"`
	Metric   string
	Featured []int
	Rotation []struct {
		Cycle    int
		Featured []int
	}
	Rewards []rankGrant
}

type openingContest struct {
	Day          int
	Name, Metric string
	Minimum      int64             `json:"min_score"`
	Top          []inventory.Delta `json:"top1"`
	Other        []rankGrant       `json:"other_ranks"`
}

type rechargeSpec struct {
	SettleMinutes int `json:"settle_after_minutes"`
	LateHours     int `json:"accept_late_payment_confirmation_hours"`
	Boards        []rechargeBoard
	Milestones    struct{ Tiers []rankGrant } `json:"personal_milestones"`
	Single        struct {
		Limit int64 `json:"claim_limit_each_tier"`
		Tiers []struct {
			Fen    int64 `json:"min_fen"`
			Grants []inventory.Delta
		}
	} `json:"single_order_bonus"`
	Consecutive struct {
		Days    int      `json:"consecutive_days"`
		Fen     int64    `json:"minimum_fen_each_day"`
		Choices []string `json:"choose_one"`
	} `json:"consecutive_recharge"`
	Opening []openingContest `json:"opening_daily_contests"`
}

func (r *CommercialRules) validateEvents() error {
	paidGold := make(map[int]bool)
	seen := make(map[string]bool)
	if r.event.LateHours <= 0 || r.event.SettleMinutes < 0 || r.event.Single.Limit <= 0 || r.event.Consecutive.Days <= 0 {
		return fmt.Errorf("invalid recharge policy")
	}
	record := func(id int) error {
		row := r.items[fmt.Sprintf("general_%d", id)]
		if row.Quality != "gold" || row.Kind != "general" || paidGold[id] {
			return fmt.Errorf("invalid or duplicate gold recharge placement %d", id)
		}
		paidGold[id] = true
		return nil
	}
	for _, b := range r.event.Boards {
		if seen[b.ID] || !slices.Contains([]string{openRecharge, weeklyRecharge, weeklySpending, mergedRecharge}, b.ID) ||
			(b.ID == weeklySpending) != (b.Metric == spentMetric) || b.ID != weeklySpending && b.Metric != paidMetric {
			return fmt.Errorf("invalid recharge board %q", b.ID)
		}
		seen[b.ID] = true
		for _, id := range b.Featured {
			if err := record(id); err != nil {
				return err
			}
		}
		for i, cycle := range b.Rotation {
			if cycle.Cycle != i+1 {
				return fmt.Errorf("invalid rotation cycle %d", cycle.Cycle)
			}
			for _, id := range cycle.Featured {
				if err := record(id); err != nil {
					return err
				}
			}
		}
		for _, payload := range b.Rewards {
			if payload.Min <= 0 || payload.Max < payload.Min || payload.Score <= 0 {
				return fmt.Errorf("invalid recharge rank reward")
			}
			if err := r.validateAssets(payload.Items, b.ID != weeklySpending); err != nil {
				return err
			}
			if b.ID == openRecharge {
				for _, row := range payload.Items {
					item := r.items[row.Asset]
					if item.Quality == "gold" && item.Kind == "general" {
						if err := record(item.General); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	for _, item := range r.items {
		if item.Kind == "general" && item.Quality == "gold" && !paidGold[item.General] {
			return fmt.Errorf("missing recharge-exclusive general %d", item.General)
		}
	}
	for i, c := range r.event.Opening {
		if c.Day != i+1 || c.Minimum <= 0 || c.Metric == "" || len(c.Other) == 0 {
			return fmt.Errorf("invalid opening contest %d", i+1)
		}
		if err := r.validateAssets(c.Top, false); err != nil {
			return err
		}
		for _, reward := range c.Other {
			if err := r.validateAssets(reward.Items, false); err != nil {
				return err
			}
		}
	}
	if len(seen) != 4 || len(r.event.Opening) != 7 {
		return fmt.Errorf("missing recharge or opening contest")
	}
	return nil
}

func (r *CommercialRules) board(id string) rechargeBoard {
	for _, b := range r.event.Boards {
		if b.ID == id {
			return b
		}
	}
	return rechargeBoard{}
}

func rechargeKey(id string, start time.Time) string { return id + ":" + commerceDay(start) }

func (s *Commercial) rankWindows(ctx context.Context, server int64, until time.Time) ([]rechargeWindow, error) {
	opened, err := s.repo.ServerOpened(ctx, server)
	if err != nil {
		return nil, err
	}
	start := clock.DayStart(opened)
	d8 := start.AddDate(0, 0, len(s.rules.event.Opening))
	makeWindow := func(id, metric, key string, from, end time.Time) rechargeWindow {
		ready := end.Add(time.Duration(s.rules.event.SettleMinutes) * time.Minute)
		if metric == paidMetric {
			ready = end.Add(time.Duration(s.rules.event.LateHours) * time.Hour)
		}
		return rechargeWindow{Key: key, Board: id, Metric: metric, Server: server, Start: from, End: end, Ready: ready}
	}
	out := []rechargeWindow{makeWindow(openRecharge, paidMetric, rechargeKey(openRecharge, start), start, d8)}
	for _, c := range s.rules.event.Opening {
		from := start.AddDate(0, 0, c.Day-1)
		end := from.AddDate(0, 0, 1)
		metric := c.Metric
		if metric == "sandtable_score_or_tower_floor" {
			active, err := s.repo.HasMetric(ctx, server, "sandtable_final_active", from, end)
			if err != nil {
				return nil, err
			}
			metric = "tower_highest_floor"
			if active {
				metric = "sandtable_score"
			}
		}
		id := "opening_day_" + strconv.Itoa(c.Day)
		w := makeWindow(id, metric, rechargeKey(id, from), from, end)
		w.Contest = c.Day
		w.Ready = end
		out = append(out, w)
	}
	weekly := s.rules.board(weeklyRecharge)
	if len(weekly.Rotation) == 0 {
		return nil, ErrCommercialConflict
	}
	for cycle, from := 0, d8; !from.After(until); cycle, from = cycle+1, from.AddDate(0, 0, 7) {
		end := from.AddDate(0, 0, 7)
		cash := makeWindow(weeklyRecharge, paidMetric, rechargeKey(weeklyRecharge, from), from, end)
		cash.Featured = weekly.Rotation[cycle%len(weekly.Rotation)].Featured
		spend := makeWindow(weeklySpending, spentMetric, rechargeKey(weeklySpending, from), from, end)
		out = append(out, cash, spend)
	}
	merges, err := s.repo.MergeWindows(ctx, server)
	if err != nil {
		return nil, err
	}
	for _, m := range merges {
		from, end := m.Opened, clock.DayStart(m.Opened).AddDate(0, 0, len(s.rules.event.Opening))
		w := makeWindow(mergedRecharge, paidMetric, mergedRecharge+":"+strconv.FormatInt(m.ID, 10), from, end)
		w.Featured = s.rules.board(mergedRecharge).Featured
		out = append(out, w)
	}
	return out, nil
}

func grantsForRank(g rankGrant, featured []int) ([]inventory.Delta, error) {
	out := slices.Clone(g.Items)
	if g.Copies <= 0 {
		return out, nil
	}
	if g.Slot < 1 || g.Slot > len(featured) {
		return nil, ErrCommercialConflict
	}
	return append(out, inventory.Delta{Asset: fmt.Sprintf("general_%d", featured[g.Slot-1]), Amount: g.Copies}), nil
}
