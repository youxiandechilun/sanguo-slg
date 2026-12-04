package liveops

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
)

type claimStatus struct {
	Kind      string            `json:"kind"`
	Key       string            `json:"key,omitempty"`
	Tier      int               `json:"tier,omitempty"`
	Day       int               `json:"day,omitempty"`
	Claimed   bool              `json:"claimed"`
	Claimable bool              `json:"claimable"`
	Condition string            `json:"condition,omitempty"`
	Grants    []inventory.Delta `json:"grants"`
}

func (s *Commercial) claimStatus(ctx context.Context, p account.State, meta commercialProfile, pass map[string]int64,
	silver, supreme []MonthlyWindow, now time.Time) ([]claimStatus, error) {
	role := p.Role
	lifetime, err := s.repo.Buckets(ctx, role, "lifetime")
	if err != nil {
		return nil, err
	}
	today, err := s.repo.Buckets(ctx, role, "day:"+commerceDay(now))
	if err != nil {
		return nil, err
	}
	active, err := s.repo.PaidEntitlements(ctx, role, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	week := commerceWeek(now)
	consecutive := s.rules.event.Consecutive
	streak, err := s.consecutiveProgress(ctx, role, week, now)
	if err != nil {
		return nil, err
	}
	award, err := s.repo.Bucket(ctx, role, "consecutive:"+commerceDay(week), "award")
	if err != nil {
		return nil, err
	}

	rows := make([]claimStatus, 0)
	add := func(row claimStatus, claimed int64, eligible bool, condition string) {
		if len(row.Grants) == 0 {
			return
		}
		row.Claimed = claimed > 0
		row.Claimable = eligible && !row.Claimed
		if !eligible && !row.Claimed {
			row.Condition = condition
		}
		rows = append(rows, row)
	}
	for _, tier := range s.rules.spec.VIP[1:] {
		add(claimStatus{Kind: "vip", Tier: tier.VIP, Grants: tier.Free}, lifetime["vip:"+strconv.Itoa(tier.VIP)],
			p.VIP >= tier.VIP, fmt.Sprintf("需 VIP %d", tier.VIP))
	}
	paidDays := 0
	if meta.FirstPaidMicros > 0 {
		paidDays = openDay(time.UnixMicro(meta.FirstPaidMicros), now)
	}
	for _, tier := range s.rules.spec.First {
		key := "first:" + strconv.Itoa(tier.Tier)
		eligible := meta.PaidFen >= tier.RMB*100 && p.Level >= 1 && meta.FirstPaidMicros > 0
		condition := fmt.Sprintf("累计有效充值满 %d 元", tier.RMB)
		add(claimStatus{Kind: "first", Tier: tier.Tier, Grants: tier.Grants}, lifetime[key], eligible, condition)
		for _, day := range tier.Days {
			reason := condition
			if eligible {
				reason = fmt.Sprintf("首充后第 %d 日开放", day.Day)
			}
			add(claimStatus{Kind: "first_day", Tier: tier.Tier, Day: day.Day, Grants: day.Grants},
				lifetime[key+":day:"+strconv.Itoa(day.Day)], eligible && paidDays >= day.Day, reason)
		}
	}
	for _, card := range []struct {
		key     string
		windows []MonthlyWindow
	}{{"silver_card", silver}, {"supreme_card", supreme}} {
		product := s.rules.products[card.key]
		add(claimStatus{Kind: "card", Key: card.key, Grants: product.Daily}, today["card:"+card.key],
			hasActiveCard(card.windows, now), "月卡尚未生效或已到期")
	}
	for _, milestone := range s.rules.products["growth_fund"].Fund {
		condition := fmt.Sprintf("需主公 Lv.%d", milestone.Level)
		if !active["growth_fund"] {
			condition = "需有效的成长基金订单"
		}
		add(claimStatus{Kind: "fund", Tier: milestone.Level, Grants: milestone.Grants},
			lifetime["fund:"+strconv.Itoa(milestone.Level)], active["growth_fund"] && p.Level >= milestone.Level, condition)
	}
	premium, plus := passAccess(pass)
	passLevel := pass["experience"] / s.rules.spec.Pass.ExpLevel
	for _, tier := range s.rules.spec.Pass.Levels {
		for _, track := range []struct {
			key, name string
			enabled   bool
			grants    []inventory.Delta
		}{{"free", "", true, tier.Free}, {"premium", "进阶", premium, tier.Premium}, {"plus", "尊享", plus, tier.Plus}} {
			condition := fmt.Sprintf("需战令 Lv.%d", tier.Level)
			if !track.enabled {
				condition = "需激活" + track.name + "战令"
			}
			add(claimStatus{Kind: "pass", Key: track.key, Tier: tier.Level, Grants: track.grants},
				pass[passClaimKey(track.key, tier.Level)], track.enabled && int64(tier.Level) <= passLevel, condition)
		}
	}
	for _, choice := range consecutive.Choices {
		condition := fmt.Sprintf("本周最高连续 %d/%d 日达标，每日有效充值满 %.2f 元", streak, consecutive.Days, float64(consecutive.Fen)/100)
		add(claimStatus{Kind: "consecutive", Key: choice, Grants: []inventory.Delta{{Asset: choice, Amount: 1}}},
			award, streak >= consecutive.Days, condition)
	}
	return rows, nil
}
