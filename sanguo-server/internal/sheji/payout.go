package sheji

import (
	"context"
	"math"
	"slices"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

const hourSeconds int64 = 3600
const resourceDivisor int64 = hourSeconds * basis

type payout struct {
	Rewards        []inventory.Delta
	Score, Reached int64
}

func amountProduct(factors ...int64) (int64, error) {
	out := int64(1)
	for _, v := range factors {
		if v < 0 || v > 0 && out > math.MaxInt64/v {
			return 0, ErrInvalid
		}
		out *= v
	}
	return out, nil
}

func secondsBetween(a, b time.Time) int64 { return max(0, b.Unix()-a.Unix()) }

func averageReached(from, gained, rate, remainder int64) int64 {
	return from + (gained*hourSeconds-remainder+rate-1)/rate
}

func activeSeconds(windows []MonthlyWindow, from, to time.Time) int64 {
	fence := from
	var active int64
	for _, w := range windows {
		start := w.From
		if start.Before(fence) {
			start = fence
		}
		end := w.Until
		if end.After(to) {
			end = to
		}
		if end.After(start) {
			active += secondsBetween(start, end)
			fence = end
		}
	}
	return active
}

func sortedMonthly(windows []MonthlyWindow) []MonthlyWindow {
	windows = slices.Clone(windows)
	slices.SortFunc(windows, func(a, b MonthlyWindow) int { return a.From.Compare(b.From) })
	return windows
}

func (r *Rules) payout(city *City, now, opened time.Time, vip int, windows []MonthlyWindow) (payout, error) {
	var out payout
	if city.ID <= 0 || city.ID > len(r.cities) || city.Owner.RoleID == 0 || city.Occupied.IsZero() ||
		vip < 0 || vip >= len(r.vipBonus) {
		return out, ErrInvalid
	}
	from := city.LastPaid
	if from.IsZero() {
		from = city.Occupied
	}
	if !now.After(from) || secondsBetween(from, now) == 0 {
		return out, nil
	}
	rule := r.cities[city.ID-1]
	rates := [4]int64{rule.Copper, rule.Material, rule.Material, rule.Material}
	credits := city.ResourceRemainder
	ordered := sortedMonthly(windows)
	for start := from; start.Before(now); {
		end := clock.DayStart(start).AddDate(0, 0, 1)
		if end.After(now) {
			end = now
		}
		scale := r.resourceScale(openingDay(start, opened))
		normal, err := amountProduct(secondsBetween(start, end), basis+r.vipBonus[vip])
		if err != nil {
			return out, err
		}
		monthly, err := amountProduct(activeSeconds(ordered, start, end), r.monthlyBonus)
		if err != nil || monthly > math.MaxInt64-normal {
			return out, ErrInvalid
		}
		for i, rate := range rates {
			sum, err := amountProduct(rate, scale, normal+monthly)
			if err != nil || sum > math.MaxInt64-credits[i] {
				return out, ErrInvalid
			}
			credits[i] += sum
		}
		start = end
	}
	out.Rewards = make([]inventory.Delta, 0, 5+len(rule.Rare))
	for i, code := range [...]string{"copper", "grain", "wood", "iron"} {
		if n := credits[i] / resourceDivisor; n > 0 {
			out.Rewards = append(out.Rewards, inventory.Delta{Asset: code, Amount: n})
		}
		city.ResourceRemainder[i] = credits[i] % resourceDivisor
	}
	scoreRate := int64(rule.Score)
	score, err := amountProduct(secondsBetween(from, now), scoreRate)
	if err != nil || score > math.MaxInt64-city.ScoreRemainder {
		return payout{}, ErrInvalid
	}
	score += city.ScoreRemainder
	out.Score = score / hourSeconds
	if out.Score > 0 {
		out.Reached = averageReached(from.Unix(), out.Score, scoreRate, city.ScoreRemainder)
		coins, err := amountProduct(out.Score, r.CoinRatio)
		if err != nil {
			return payout{}, err
		}
		out.Rewards = append(out.Rewards, inventory.Delta{Asset: "sheji_coins", Amount: coins})
	}
	city.ScoreRemainder = score % hourSeconds
	interval := r.RareHours * hourSeconds
	cycles := secondsBetween(city.Occupied, now)/interval - secondsBetween(city.Occupied, from)/interval
	if cycles > 0 {
		for _, item := range rule.Rare {
			n, err := amountProduct(item.Amount, cycles)
			if err != nil {
				return payout{}, err
			}
			out.Rewards = append(out.Rewards, inventory.Delta{Asset: item.Asset, Amount: n})
		}
	}
	city.LastPaid = now.UTC().Truncate(time.Second)
	return out, nil
}

func (s *Service) settleCity(ctx context.Context, city *City, week int, at, opened time.Time, mail bool) ([]inventory.Delta, error) {
	if city.Owner.RoleID == 0 {
		return nil, nil
	}
	state, err := s.accounts.Progress(ctx, city.Owner)
	if err != nil {
		return nil, err
	}
	var windows []MonthlyWindow
	if s.monthly != nil {
		from := city.LastPaid
		if from.IsZero() {
			from = city.Occupied
		}
		windows, err = s.monthly(ctx, city.Owner, from, at)
		if err != nil {
			return nil, err
		}
	}
	prior := city.LastPaid
	priorRemainder := city.ScoreRemainder
	value, err := s.rules.payout(city, at, opened, state.VIP, windows)
	if err != nil {
		return nil, err
	}
	if value.Score > 0 {
		if err := s.repo.AddScore(ctx, city.Owner, week, value.Score, value.Reached); err != nil {
			return nil, err
		}
	}
	if len(value.Rewards) > 0 {
		key := cityIncomeKey(city.ID, week, city.Version, prior.Unix(), city.LastPaid.Unix())
		if mail {
			if err := s.mail.Enqueue(ctx, city.Owner, key, "社稷百城驻守收益", value.Rewards); err != nil {
				return nil, err
			}
		} else if err := s.assets.ApplyWithReason(ctx, city.Owner, key, "sheji.city.production", value.Rewards); err != nil {
			return nil, err
		}
	}
	if s.events != nil {
		if prior.IsZero() {
			prior = city.Occupied
		}
		if err := s.recordCityAccrual(ctx, *city, week, prior, priorRemainder); err != nil {
			return nil, err
		}
	}
	return value.Rewards, nil
}
