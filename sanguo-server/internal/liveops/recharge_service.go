package liveops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

type paidBefore struct {
	Window  rechargeWindow
	Leaders []rechargeRow
	Notify  bool
}

func (s *Commercial) paymentRankBefore(ctx context.Context, server int64, paidAt, now time.Time) ([]paidBefore, error) {
	windows, err := s.rankWindows(ctx, server, paidAt)
	if err != nil {
		return nil, err
	}
	pending := make([]rechargeWindow, 0)
	for _, w := range windows {
		if w.Metric == paidMetric && !paidAt.Before(w.Start) && paidAt.Before(w.End) && now.Before(w.Ready) {
			pending = append(pending, w)
		}
	}
	slices.SortFunc(pending, func(a, b rechargeWindow) int {
		if a.Key < b.Key {
			return -1
		}
		if a.Key > b.Key {
			return 1
		}
		return 0
	})
	var before []paidBefore
	for _, w := range pending {
		finished, err := s.repo.LockSettlement(ctx, w.Server, w.Key)
		if err != nil {
			return nil, err
		}
		if finished {
			continue
		}
		_, frozen, err := s.repo.FrozenRanking(ctx, w.Server, w.Key)
		if err != nil {
			return nil, err
		}
		if frozen {
			continue
		}
		row := paidBefore{Window: w, Notify: s.events != nil && now.Before(w.End)}
		if row.Notify {
			row.Leaders, err = s.repo.Ranking(ctx, w, 3, 0)
			if err != nil {
				return nil, err
			}
		}
		before = append(before, row)
	}
	return before, nil
}

func (s *Commercial) paymentRankAfter(ctx context.Context, role model.Role, before []paidBefore, channel, order, event string, now time.Time) error {
	for _, b := range before {
		if !b.Notify || !now.Before(b.Window.End) {
			continue
		}
		leaders, err := s.repo.Ranking(ctx, b.Window, 3, 0)
		if err != nil {
			return err
		}
		if slices.EqualFunc(b.Leaders, leaders, func(a, b rechargeRow) bool { return a.Role.RoleID == b.Role.RoleID }) {
			continue
		}
		key := commercialKey("rank.changed", b.Window.Key, channel, order, event)
		if s.rankAnalytics != nil {
			for i, leader := range leaders {
				if i < len(b.Leaders) && b.Leaders[i].Role == leader.Role {
					continue
				}
				fact := model.RechargeRankFact{Board: b.Window.Board, Period: b.Window.Key, Position: i + 1, TotalJade: leader.Score}
				if err := s.rankAnalytics.RecordRechargeRank(ctx, leader.Role, key, now, fact); err != nil {
					return err
				}
			}
		}
		if err := s.events.RecordGameEvent(ctx, role, model.GameEvent{ID: key, At: now, Notice: &model.GameNotice{
			Kind: "recharge_rank_changed", Subject: b.Window.Key, Text: "充值风云榜前三名次发生变化", Entry: "recharge",
		}}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Commercial) OpenMergedBoard(ctx context.Context, server, mergeID int64, opened time.Time) error {
	if server <= 0 || mergeID <= 0 || opened.IsZero() {
		return ErrCommercialInvalid
	}
	return s.repo.InsertMergeWindow(ctx, server, MergeWindow{ID: mergeID, Opened: opened})
}

func (s *Commercial) RecordContest(ctx context.Context, role model.Role, metric, source string, score int64, at time.Time, absolute bool) error {
	if !safeCommercialRole(role) || score < 0 || source == "" || at.IsZero() {
		return ErrCommercialInvalid
	}
	switch metric {
	case "account_level", "barracks_and_equip_level_sum", "city_score", "equipped_gem_and_refine_level_sum", "sandtable_score",
		"sandtable_final_active", "tower_highest_floor", "mount_and_barracks_level_sum", "max_formation_power":
	default:
		return ErrCommercialInvalid
	}
	return s.repo.RecordMetric(ctx, commercialMetric{Role: role, Source: commercialKey("metric", source), Metric: metric, Value: score, At: at.UnixMicro(), Absolute: absolute})
}

type rechargeView struct {
	Board    string        `json:"board"`
	ID       string        `json:"period"`
	Start    time.Time     `json:"starts_at"`
	End      time.Time     `json:"ends_at"`
	Ready    time.Time     `json:"settles_after"`
	Metric   string        `json:"metric"`
	Featured []int         `json:"featured,omitempty"`
	Leaders  []rechargeRow `json:"leaders"`
}

func (s *Commercial) rankingState(ctx context.Context, p account.State, key string, now time.Time) (CommercialResult, error) {
	windows, err := s.rankWindows(ctx, p.ServerID, now)
	if err != nil {
		return CommercialResult{}, err
	}
	var out []rechargeView
	for i := len(windows) - 1; i >= 0; i-- {
		w := windows[i]
		if key != "" && key != w.Key && key != w.Board || now.Before(w.Start) {
			continue
		}
		if key == "" && now.After(w.Ready.AddDate(0, 0, 7)) {
			continue
		}
		rows, frozen, err := s.repo.FrozenRanking(ctx, w.Server, w.Key)
		if err != nil {
			return CommercialResult{}, err
		}
		if !frozen {
			rows, err = s.repo.Ranking(ctx, w, 80, 0)
			if err != nil {
				return CommercialResult{}, err
			}
		}
		if len(rows) > 80 {
			rows = rows[:80]
		}
		out = append(out, rechargeView{Board: w.Board, ID: w.Key, Start: w.Start.UTC(), End: w.End.UTC(), Ready: w.Ready.UTC(), Metric: w.Metric, Featured: w.Featured, Leaders: rows})
		if key != "" {
			break
		}
	}
	if key != "" && len(out) == 0 {
		return CommercialResult{}, ErrCommercialMissing
	}
	return commercialResult(out)
}

func (s *Commercial) Tick(ctx context.Context, server int64, now time.Time) error {
	if server <= 0 {
		return ErrCommercialInvalid
	}
	windows, err := s.rankWindows(ctx, server, now)
	if err != nil {
		return err
	}
	for _, w := range windows {
		if err := s.announceRush(ctx, w, now); err != nil {
			return err
		}
		if now.Before(w.Ready) {
			continue
		}
		if err := s.settleRanking(ctx, w); err != nil {
			return fmt.Errorf("settle commercial %s: %w", w.Key, err)
		}
	}
	return s.runFirstRechargeFollowups(ctx, server, now)
}

// TickMergedSource finishes already-open source periods after the route moves.
// Sources retain their period keys and confirmed-at reconciliation window.
func (s *Commercial) TickMergedSource(ctx context.Context, source int64, cutover, now time.Time) error {
	if source <= 0 || cutover.IsZero() || now.IsZero() {
		return ErrCommercialInvalid
	}
	if now.Before(cutover) {
		return nil
	}
	sourceWindows, err := s.rankWindows(ctx, source, cutover)
	if err != nil {
		return err
	}
	for _, original := range sourceWindows {
		effective, active := cutCommercialWindow(original, cutover)
		if !active || now.Before(effective.Ready) {
			continue
		}
		if err := s.settleRanking(ctx, effective); err != nil {
			return fmt.Errorf("settle merged source commercial %s: %w", effective.Key, err)
		}
	}
	return nil
}

func cutCommercialWindow(w rechargeWindow, cutover time.Time) (rechargeWindow, bool) {
	if !w.Start.Before(cutover) {
		return rechargeWindow{}, false
	}
	if w.End.After(cutover) {
		grace := w.Ready.Sub(w.End)
		w.End = cutover
		w.Ready = cutover.Add(grace)
	}
	return w, true
}

func (s *Commercial) announceRush(ctx context.Context, w rechargeWindow, now time.Time) error {
	if s.events == nil || w.Metric != paidMetric || now.Before(w.End.Add(-5*time.Minute)) || !now.Before(w.End) {
		return nil
	}
	before, err := s.repo.Ranking(ctx, w, 1, 0)
	if err != nil || len(before) == 0 {
		return err
	}
	role, err := s.repo.CurrentRole(ctx, before[0].Role.OriginServerID, before[0].Role.RoleID)
	if err != nil {
		return err
	}
	return s.events.RecordGameEvent(ctx, role, model.GameEvent{ID: commercialKey("rank.rush", w.Key), At: w.End.Add(-5 * time.Minute),
		Notice: &model.GameNotice{Kind: "recharge_rank_changed", Subject: w.Key, Text: "充值风云榜进入最后五分钟，名次以核账结果为准", Entry: "recharge"}})
}

func (s *Commercial) runFirstRechargeFollowups(ctx context.Context, server int64, now time.Time) error {
	period := "first.followups:" + commerceDay(now)
	done := false
	if err := s.repo.Within(ctx, func(ctx context.Context) error {
		var err error
		done, err = s.repo.LockSettlement(ctx, server, period)
		return err
	}); err != nil {
		return err
	}
	if done {
		return nil
	}
	if err := s.sendMaturedFirst(ctx, server, now); err != nil {
		return err
	}
	return s.repo.MarkSettlement(ctx, server, period)
}

func (s *Commercial) settleRanking(ctx context.Context, w rechargeWindow) error {
	var ranks []rechargeRow
	var done bool
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		var err error
		done, err = s.repo.LockSettlement(ctx, w.Server, w.Key)
		if err != nil || done {
			return err
		}
		rows, frozen, err := s.repo.FrozenRanking(ctx, w.Server, w.Key)
		if err != nil {
			return err
		}
		if !frozen {
			rows, err = s.rankedRewardsSnapshot(ctx, w)
			if err != nil {
				return err
			}
			if err := s.repo.FreezeRanking(ctx, w.Server, w.Key, rows); err != nil {
				return err
			}
		}
		ranks = rows
		return nil
	})
	if err != nil {
		return err
	}
	if done {
		if w.Board == openRecharge {
			return s.backfillOpeningRankTitles(ctx, w)
		}
		return nil
	}
	for _, row := range ranks {
		if err := s.deliverRank(ctx, w, row); err != nil {
			return err
		}
	}
	return s.repo.MarkSettlement(ctx, w.Server, w.Key)
}

func (s *Commercial) rankedRewardsSnapshot(ctx context.Context, w rechargeWindow) ([]rechargeRow, error) {
	var out []rechargeRow
	for offset := 0; ; offset += 80 {
		rows, err := s.repo.Ranking(ctx, w, 80, offset)
		if err != nil {
			return nil, err
		}
		advance := false
		for _, row := range rows {
			needed := row.Rank <= 80
			if w.Board == weeklyRecharge {
				for _, threshold := range s.rules.event.Milestones.Tiers {
					needed = needed || row.Score >= threshold.Score
				}
			}
			if needed {
				out = append(out, row)
				advance = true
			}
		}
		if len(rows) < 80 || !advance || w.Board != weeklyRecharge {
			return out, nil
		}
	}
}

func (s *Commercial) deliverRank(ctx context.Context, w rechargeWindow, row rechargeRow) error {
	var grant rankGrant
	if w.Contest > 0 {
		event := s.rules.event.Opening[w.Contest-1]
		if row.Rank == 1 {
			grant = rankGrant{Min: 1, Max: 1, Score: event.Minimum, Items: event.Top}
		}
		for _, g := range event.Other {
			if row.Rank >= g.Min && row.Rank <= g.Max {
				grant = g
				break
			}
		}
	} else {
		for _, g := range s.rules.board(w.Board).Rewards {
			if row.Rank >= g.Min && row.Rank <= g.Max {
				grant = g
				break
			}
		}
	}
	var payouts []struct {
		key   string
		value rankGrant
	}
	if grant.Min != 0 && row.Score >= grant.Score {
		payouts = append(payouts, struct {
			key   string
			value rankGrant
		}{"rank", grant})
	}
	if w.Board == weeklyRecharge {
		for i, g := range s.rules.event.Milestones.Tiers {
			if row.Score >= g.Score {
				payouts = append(payouts, struct {
					key   string
					value rankGrant
				}{"milestone:" + strconv.Itoa(i+1), g})
			}
		}
	}
	if len(payouts) == 0 {
		return nil
	}
	role, err := s.repo.CurrentRole(ctx, row.Role.OriginServerID, row.Role.RoleID)
	if err != nil {
		return err
	}
	return s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		profile, err := s.repo.Profile(ctx, role)
		if err != nil {
			return err
		}
		for _, p := range payouts {
			key, err := s.oneClaim(ctx, role, w.Key, p.key)
			if errors.Is(err, ErrCommercialConflict) {
				continue
			}
			if err != nil {
				return err
			}
			grants, err := grantsForRank(p.value, w.Featured)
			if err != nil {
				return err
			}
			grants = s.takeDebt(&profile, grants)
			if w.Board == openRecharge {
				if err := s.grantOpeningRankTitles(ctx, role, grants); err != nil {
					return err
				}
			}
			name := "充值风云榜结算奖励"
			if w.Contest > 0 {
				name = "开服主题冲榜奖励"
			}
			if w.Board == weeklySpending {
				name = "每周元宝消费榜奖励"
			}
			if err := s.queue(ctx, role, key, name, grants, s.mail.EnqueueRanked); err != nil {
				return err
			}
		}
		return s.repo.SaveProfile(ctx, role, profile)
	})
}
