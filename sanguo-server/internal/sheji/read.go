package sheji

import (
	"context"
	"time"

	"sanguo-server/internal/model"
)

func (s *Service) read(ctx context.Context, role model.Role, vip int, cmd Command, week int, at, opened time.Time) (Result, error) {
	var result Result
	err := s.repo.Within(ctx, func(tx context.Context) error {
		if err := s.checkWeek(tx, role.ServerID, week, at); err != nil {
			return err
		}
		result.Week = week
		switch cmd.Action {
		case "list":
			cities, err := s.repo.Cities(tx, role.ServerID, false)
			if err != nil {
				return err
			}
			result.Cities = make([]CityView, 0, len(cities))
			for _, city := range cities {
				result.Cities = append(result.Cities, s.view(city, at, opened))
			}
		case "city":
			city, err := s.repo.City(tx, role.ServerID, cmd.City, false)
			if err != nil {
				return err
			}
			view := s.view(city, at, opened)
			result.City = &view
			if city.Owner == role {
				return s.preview(tx, role, &city, vip, at, opened, &result)
			}
		case "status":
			if err := s.preview(tx, role, nil, vip, at, opened, &result); err != nil {
				return err
			}
		case "rank":
			selected := cmd.Week
			if selected == 0 {
				selected = week
			}
			if _, err := weekStart(selected); err != nil || selected > week {
				return ErrInvalid
			}
			rankings, err := s.repo.Rankings(tx, role, selected, at.Unix(), selected == week)
			if err != nil {
				return err
			}
			result.Week = selected
			for i := range rankings {
				place := rankings[i]
				if place.Role == role {
					result.Mine = &place
				}
				if place.Rank <= 100 {
					result.Rankings = append(result.Rankings, place)
				}
			}
		}
		return nil
	})
	return result, err
}

func (s *Service) preview(ctx context.Context, role model.Role, city *City, vip int, at, opened time.Time, result *Result) error {
	if err := s.repo.LockRole(ctx, role); err != nil {
		return err
	}
	previous, err := s.repo.Orders(ctx, role)
	if err != nil {
		return err
	}
	orders := s.ordersAt(previous, at, vip)
	if orders != previous {
		if err := s.repo.PutOrders(ctx, role, orders); err != nil {
			return err
		}
	}
	result.Orders, result.OrderCap = &orders, s.rules.orderCap(vip)
	if city == nil {
		current, err := s.owned(ctx, role)
		if err != nil {
			return err
		}
		if current.ID == 0 {
			return nil
		}
		city = &current
		view := s.view(*city, at, opened)
		result.City = &view
	}
	var windows []MonthlyWindow
	if s.monthly != nil {
		from := city.LastPaid
		if from.IsZero() {
			from = city.Occupied
		}
		windows, err = s.monthly(ctx, role, from, at)
		if err != nil {
			return err
		}
	}
	payout, err := s.rules.payout(city, at, opened, vip, windows)
	if err != nil {
		return err
	}
	result.Rewards = payout.Rewards
	return nil
}

func (s *Service) view(city City, at, opened time.Time) CityView {
	rule := s.rules.cities[city.ID-1]
	day := openingDay(at, opened)
	scale := s.rules.resourceScale(day)
	view := CityView{ID: city.ID, Name: rule.Name, Tier: rule.Tier, Version: city.Version,
		CopperPerHour: rule.Copper * scale, MaterialPerHour: rule.Material * scale, ScorePerHour: int64(rule.Score), Rare: rule.Rare}
	if city.Owner.RoleID == 0 {
		view.DefensePower = s.rules.neutralPower(rule, day)
		return view
	}
	view.Owner = &city.Owner
	view.ShieldUntil = &city.Shield
	view.DefensePower = city.DefensePower
	if !city.Fatigue.IsZero() {
		view.FatigueAt = &city.Fatigue
	}
	view.FatigueStacks, _, _ = fatigue(rule, city, at)
	if city.Defense != nil && len(city.Defense.Power) > 0 {
		view.DefensePower = city.Defense.Power[0]
	}
	return view
}
