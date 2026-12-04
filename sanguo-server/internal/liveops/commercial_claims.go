package liveops

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func (s *Commercial) claim(ctx context.Context, p account.State, c CommercialCommand, now time.Time) (CommercialResult, error) {
	role := p.Role
	var grants []inventory.Delta
	var period, key string
	var err error
	switch c.Kind {
	case "vip":
		if c.Tier < 1 || c.Tier > p.VIP || c.Tier >= len(s.rules.spec.VIP) {
			return CommercialResult{}, ErrCommercialLocked
		}
		period, key = "lifetime", "vip:"+strconv.Itoa(c.Tier)
		grants = s.rules.spec.VIP[c.Tier].Free
	case "first", "first_day":
		if c.Tier < 1 || c.Tier > len(s.rules.spec.First) {
			return CommercialResult{}, ErrCommercialInvalid
		}
		meta, err := s.repo.Profile(ctx, role)
		if err != nil {
			return CommercialResult{}, err
		}
		row := s.rules.spec.First[c.Tier-1]
		if meta.PaidFen < row.RMB*100 || p.Level < 1 || meta.FirstPaidMicros <= 0 {
			return CommercialResult{}, ErrCommercialLocked
		}
		period, key = "lifetime", "first:"+strconv.Itoa(c.Tier)
		if c.Kind == "first" {
			grants = row.Grants
			break
		}
		if c.Day < 1 || c.Day > len(row.Days) || row.Days[c.Day-1].Day != c.Day ||
			openDay(time.UnixMicro(meta.FirstPaidMicros), now) < c.Day {
			return CommercialResult{}, ErrCommercialLocked
		}
		key += ":day:" + strconv.Itoa(c.Day)
		grants = row.Days[c.Day-1].Grants
	case "card":
		product := s.rules.products[c.Key]
		if product.Days <= 0 || len(product.Daily) == 0 {
			return CommercialResult{}, ErrCommercialInvalid
		}
		paid, err := s.repo.CardOrders(ctx, role)
		if err != nil {
			return CommercialResult{}, err
		}
		if !hasActiveCard(s.cardWindows(paid, product.ID), now) {
			return CommercialResult{}, ErrCommercialLocked
		}
		period, key = "day:"+commerceDay(now), "card:"+product.ID
		grants = product.Daily
	case "fund":
		product := s.rules.products["growth_fund"]
		i := slices.IndexFunc(product.Fund, func(row struct {
			Level  int `json:"account_level"`
			Grants []inventory.Delta
		}) bool {
			return row.Level == c.Tier
		})
		if i < 0 || p.Level < c.Tier {
			return CommercialResult{}, ErrCommercialLocked
		}
		active, err := s.repo.PaidEntitlements(ctx, role, time.Time{}, time.Time{})
		if err != nil {
			return CommercialResult{}, err
		}
		if !active["growth_fund"] {
			return CommercialResult{}, ErrCommercialLocked
		}
		period, key = "lifetime", "fund:"+strconv.Itoa(c.Tier)
		grants = product.Fund[i].Grants
	case "pass":
		period, key, grants, err = s.passClaim(ctx, p, c, now)
		if err != nil {
			return CommercialResult{}, err
		}
	case "consecutive":
		period, key, grants, err = s.consecutiveClaim(ctx, p, c, now)
		if err != nil {
			return CommercialResult{}, err
		}
	default:
		return CommercialResult{}, ErrCommercialInvalid
	}
	source, err := s.oneClaim(ctx, role, period, key)
	if err != nil {
		return CommercialResult{}, err
	}
	meta, err := s.repo.Profile(ctx, role)
	if err != nil {
		return CommercialResult{}, err
	}
	actual, repaid := applyCommercialDebt(&meta, grants)
	if err := s.issue(ctx, role, source, c.Kind, actual); err != nil {
		return CommercialResult{}, err
	}
	if c.Kind == "fund" || c.Kind == "pass" && c.Key != "free" {
		if err := s.saveEntitlementClaim(ctx, role, source, actual, repaid); err != nil {
			return CommercialResult{}, err
		}
	}
	if err := s.repo.SaveProfile(ctx, role, meta); err != nil {
		return CommercialResult{}, err
	}
	return commercialResult(actual)
}

func (s *Commercial) passClaim(ctx context.Context, p account.State, c CommercialCommand, now time.Time) (string, string, []inventory.Delta, error) {
	pass := s.rules.spec.Pass
	if c.Tier < 1 || c.Tier > pass.Max {
		return "", "", nil, ErrCommercialInvalid
	}
	period, values, err := s.paidPassState(ctx, p, now)
	if err != nil {
		return "", "", nil, err
	}
	if int64(c.Tier) > values["experience"]/pass.ExpLevel {
		return "", "", nil, ErrCommercialLocked
	}
	row := pass.Levels[c.Tier-1]
	premium, plus := passAccess(values)
	var selected []inventory.Delta
	switch c.Key {
	case "free":
		selected = row.Free
	case "premium":
		if !premium {
			return "", "", nil, ErrCommercialLocked
		}
		selected = row.Premium
	case "plus":
		if !plus {
			return "", "", nil, ErrCommercialLocked
		}
		selected = row.Plus
	default:
		return "", "", nil, ErrCommercialInvalid
	}
	return period, passClaimKey(c.Key, c.Tier), selected, nil
}

func (s *Commercial) CreditActivity(ctx context.Context, role model.Role, at time.Time, source string, points int64) error {
	if !safeCommercialRole(role) || at.IsZero() || source == "" || points <= 0 {
		return ErrCommercialInvalid
	}
	return s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		p, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return err
		}
		pass := s.rules.spec.Pass
		period, err := purchasePeriod("season", p.OpenedAt, at, pass.Days)
		if err != nil {
			return err
		}
		if _, err := s.oneClaim(ctx, role, period, commercialKey("activity", source)); err != nil {
			if errors.Is(err, ErrCommercialConflict) {
				return nil
			}
			return err
		}
		exp, err := s.repo.Bucket(ctx, role, period, "experience")
		if err != nil {
			return err
		}
		if points > math.MaxInt64/pass.ExpPoint {
			return ErrCommercialInvalid
		}
		limit := int64(pass.Max) * pass.ExpLevel
		next := exp + min(max(0, limit-exp), points*pass.ExpPoint)
		if err := s.repo.PutBucket(ctx, role, period, "experience", next); err != nil {
			return err
		}
		if s.passChanged != nil && exp/pass.ExpLevel != next/pass.ExpLevel {
			s.passChanged(ctx, role)
		}
		return nil
	})
}

func (s *Commercial) cardWindows(rows []paymentRow, sku string) []MonthlyWindow {
	cfg := s.rules.products[sku]
	var spans []MonthlyWindow
	if cfg.Days <= 0 {
		return nil
	}
	for _, order := range rows {
		if order.SKU != sku || order.RefundMicros != 0 {
			continue
		}
		paid := time.UnixMicro(order.PaidMicros).UTC()
		if len(spans) > 0 {
			tail := &spans[len(spans)-1]
			if !paid.After(tail.End) {
				tail.End = tail.End.In(clock.Location()).AddDate(0, 0, cfg.Days).UTC()
				continue
			}
		}
		spans = append(spans, MonthlyWindow{Start: paid, End: clock.DayStart(paid).AddDate(0, 0, cfg.Days).UTC(), BonusBP: cfg.Effect.CityBP})
	}
	return spans
}

func hasActiveCard(windows []MonthlyWindow, now time.Time) bool {
	return slices.ContainsFunc(windows, func(window MonthlyWindow) bool {
		return !now.Before(window.Start) && now.Before(window.End)
	})
}

func (s *Commercial) MonthlyWindows(ctx context.Context, role model.Role, from, until time.Time) ([]MonthlyWindow, error) {
	if from.Equal(until) {
		return nil, nil
	}
	if from.After(until) {
		return nil, ErrCommercialInvalid
	}
	rows, err := s.repo.CardOrders(ctx, role)
	if err != nil {
		return nil, err
	}
	var out []MonthlyWindow
	for _, cfg := range s.rules.spec.Products {
		if cfg.Effect.CityBP <= 0 {
			continue
		}
		for _, span := range s.cardWindows(rows, cfg.ID) {
			if !span.Start.Before(until) || !from.Before(span.End) {
				continue
			}
			if span.Start.Before(from) {
				span.Start = from
			}
			if span.End.After(until) {
				span.End = until
			}
			out = append(out, span)
		}
	}
	return out, nil
}

func (s *Commercial) consecutiveClaim(ctx context.Context, p account.State, c CommercialCommand, now time.Time) (string, string, []inventory.Delta, error) {
	cfg := s.rules.event.Consecutive
	if !slices.Contains(cfg.Choices, c.Key) {
		return "", "", nil, ErrCommercialInvalid
	}
	start := commerceWeek(now)
	streak, err := s.consecutiveProgress(ctx, p.Role, start, now)
	if err != nil {
		return "", "", nil, err
	}
	if streak < cfg.Days {
		return "", "", nil, ErrCommercialLocked
	}
	return "consecutive:" + commerceDay(start), "award", []inventory.Delta{{Asset: c.Key, Amount: 1}}, nil
}

func (s *Commercial) consecutiveProgress(ctx context.Context, role model.Role, start, now time.Time) (int, error) {
	paid, err := s.repo.RecentPaidDays(ctx, role, start, now.Add(time.Microsecond))
	if err != nil {
		return 0, err
	}
	best := 0
	streak := 0
	for day := start; !day.After(now); day = day.AddDate(0, 0, 1) {
		if paid[commerceDay(day)] >= s.rules.event.Consecutive.Fen {
			streak++
			best = max(best, streak)
		} else {
			streak = 0
		}
	}
	return best, nil
}

func (s *Commercial) sendMaturedFirst(ctx context.Context, server int64, now time.Time) error {
	var after int64
	for {
		rows, err := s.repo.FirstRechargeFollowups(ctx, server, after, 80)
		if err != nil {
			return err
		}
		for _, role := range rows {
			err := s.repo.Within(ctx, func(ctx context.Context) error {
				if err := s.repo.LockRole(ctx, role); err != nil {
					return err
				}
				p, err := s.repo.Profile(ctx, role)
				if err != nil || p.FirstPaidMicros <= 0 {
					return err
				}
				for _, t := range s.rules.spec.First {
					if p.PaidFen < t.RMB*100 {
						continue
					}
					for _, d := range t.Days {
						// A matured prior day is mailed after the daily boundary. The
						// current day remains available as a direct claim.
						if openDay(time.UnixMicro(p.FirstPaidMicros), now) <= d.Day {
							continue
						}
						key, err := s.oneClaim(ctx, role, "lifetime", "first:"+strconv.Itoa(t.Tier)+":day:"+strconv.Itoa(d.Day))
						if errors.Is(err, ErrCommercialConflict) {
							continue
						}
						if err != nil {
							return err
						}
						grants := s.takeDebt(&p, d.Grants)
						if err := s.queue(ctx, role, key, "首充补领奖励", grants, s.mail.EnqueuePurchase); err != nil {
							return err
						}
					}
				}
				return s.repo.SaveProfile(ctx, role, p)
			})
			if errors.Is(err, ErrCommercialMissing) {
				continue
			}
			if err != nil {
				return err
			}
		}
		if len(rows) < 80 {
			return nil
		}
		after = rows[len(rows)-1].RoleID
	}
}
