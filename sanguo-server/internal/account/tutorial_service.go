package account

import (
	"context"
	"strconv"
	"time"

	"sanguo-server/internal/model"
)

// CompleteTutorialTrial is called by the tutorial battle or by the player's valid skip action.
func (state State) TutorialTrialPending() bool { return state.TutorialFlags&trialDone == 0 }

func (s *Service) CompleteTutorialTrial(ctx context.Context, role model.Role, requestID string) (MutationResult, error) {
	return s.mutate(ctx, role, requestID, "tutorial_trial", "",
		func(_ context.Context, _ time.Time, state *State, _ *int64) error {
			if state.TutorialFlags&trialDone != 0 {
				return ErrTutorial
			}
			state.TutorialFlags |= trialDone
			return nil
		})
}

func (s *Service) CheckRecruitTutorial(ctx context.Context, role model.Role, trigger string) error {
	return s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		_, err = s.rules.recruitTutorialFlag(state, trigger)
		return err
	})
}

func (s *Service) CompleteRecruitTutorial(ctx context.Context, role model.Role, trigger string) error {
	return s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		flag, err := s.rules.recruitTutorialFlag(state, trigger)
		if err != nil {
			return err
		}
		state.TutorialFlags |= flag
		return s.repo.SaveState(tx, state)
	})
}

func (r *Rules) recruitTutorialFlag(state State, trigger string) (uint8, error) {
	switch trigger {
	case "free_first_single":
		if state.TutorialFlags&trialDone != 0 && state.TutorialFlags&firstDrawDone == 0 {
			return firstDrawDone, nil
		}
	case "first_guided_ten":
		if state.TutorialFlags&firstDrawDone != 0 && state.TutorialFlags&guidedTenDone == 0 && state.MainClears >= r.deployTarget {
			return guidedTenDone, nil
		}
	}
	return 0, ErrTutorial
}

// RecordTutorialTerrain receives the encounter stage selected by the PVE domain.
func (s *Service) RecordTutorialTerrain(ctx context.Context, role model.Role, requestID string, stage int) (MutationResult, error) {
	if stage != s.rules.pve.Main.TutorialLoan.Stage {
		return MutationResult{}, ErrInvalid
	}
	return s.mutate(ctx, role, requestID, "tutorial_terrain", strconv.Itoa(stage),
		func(_ context.Context, _ time.Time, state *State, _ *int64) error {
			if state.MainClears < stage-1 {
				return ErrTutorial
			}
			state.TutorialFlags |= terrainDone
			return nil
		})
}

// RecordTutorialCity receives the first qualifying occupation from the sheji domain.
func (s *Service) RecordTutorialCity(ctx context.Context, role model.Role, requestID string) (MutationResult, error) {
	return s.mutate(ctx, role, requestID, "tutorial_city", "",
		func(_ context.Context, _ time.Time, state *State, _ *int64) error {
			if state.Level < s.rules.cityTarget {
				return ErrTutorial
			}
			state.TutorialFlags |= cityDone
			return nil
		})
}

func (s *Service) AcknowledgeOpeningOffer(ctx context.Context, role model.Role, requestID string) (MutationResult, error) {
	return s.mutate(ctx, role, requestID, "opening_offer", "",
		func(_ context.Context, now time.Time, state *State, _ *int64) error {
			gate := s.rules.features["opening_offer"]
			if !s.rules.available(gate, *state, openingDay(state.OpenedAt, now), false) {
				return ErrUnavailable
			}
			state.OfferShown = gate.ShowOnce
			return nil
		})
}
