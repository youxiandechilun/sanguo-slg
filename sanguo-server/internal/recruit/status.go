package recruit

import (
	"context"
	"errors"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type HallStatus struct {
	HallID HallID `json:"hall_id"`
	Pity   Pity   `json:"pity"`
}

type CopperStatus struct {
	DailyLimit int `json:"daily_limit"`
	Remaining  int `json:"remaining"`
}

type TutorialStatus struct {
	FirstSingle bool `json:"free_first_single"`
	GuidedTen   bool `json:"first_guided_ten"`
}

type RecruitStatus struct {
	BusinessDay int            `json:"business_day"`
	Halls       [2]HallStatus  `json:"halls"`
	Copper      CopperStatus   `json:"normal_copper"`
	Tutorials   TutorialStatus `json:"tutorials"`
}

func (s *Service) Status(ctx context.Context, role model.Role) (RecruitStatus, error) {
	var result RecruitStatus
	err := s.repo.Transact(ctx, role, func(tx context.Context, legacyRed int) error {
		result.BusinessDay = copperBusinessDay(s.now().In(clock.Location()))
		for i, id := range [...]HallID{NormalHall, AdvancedHall} {
			state, err := s.repo.LoadHall(tx, role, id)
			if err != nil {
				return err
			}
			rules := s.rules.halls[id]
			if state.ID == 0 {
				state.Pity = rules.initialPity(legacyRed)
			}
			result.Halls[i] = HallStatus{HallID: id, Pity: state.Pity}
			if id == NormalHall {
				result.Copper = CopperStatus{DailyLimit: rules.CopperDailyLimit}
				switch {
				case state.CopperDate < result.BusinessDay:
					result.Copper.Remaining = rules.CopperDailyLimit
				case state.CopperDate == result.BusinessDay:
					result.Copper.Remaining = max(0, rules.CopperDailyLimit-state.CopperUsed)
				}
			}
		}
		var err error
		result.Tutorials.FirstSingle, err = s.tutorialAvailable(tx, role, s.rules.tutorials[FirstSingle])
		if err != nil {
			return err
		}
		result.Tutorials.GuidedTen, err = s.tutorialAvailable(tx, role, s.rules.tutorials[GuidedTen])
		return err
	})
	if err != nil {
		return RecruitStatus{}, err
	}
	return result, nil
}

func (s *Service) tutorialAvailable(ctx context.Context, role model.Role, rule tutorialRule) (bool, error) {
	_, completed, err := s.repo.FindTutorialReceipt(ctx, role, rule.HallID, rule.Trigger)
	if err != nil || completed {
		return false, err
	}
	if err := s.checkTutorial(ctx, role, rule); err != nil {
		if errors.Is(err, ErrTutorial) {
			return false, nil
		}
		return false, err
	}
	if !rule.Charged {
		return true, nil
	}
	balance, err := s.assets.Balance(ctx, role, rule.CostItem)
	return err == nil && balance >= rule.CostQuantity, err
}
