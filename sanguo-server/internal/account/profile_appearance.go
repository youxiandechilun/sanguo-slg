package account

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"

	"sanguo-server/internal/model"
)

type AppearanceSelection struct {
	FrameID string `json:"frame_id"`
	TitleID string `json:"title_id"`
}

type AppearanceUpdate struct {
	FrameID *string `json:"frame_id,omitempty"`
	TitleID *string `json:"title_id,omitempty"`
}

type AppearanceOption struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Condition string `json:"condition"`
	Unlocked  bool   `json:"unlocked"`
}

type AppearanceChoices struct {
	AppearanceSelection
	Frames []AppearanceOption `json:"frames"`
	Titles []AppearanceOption `json:"titles"`
}

type appearanceProfile struct {
	AppearanceSelection
	Earned map[string]bool
}

type appearanceRepository interface {
	LoadAppearance(context.Context, model.Role) (appearanceProfile, error)
	SaveAppearance(context.Context, model.Role, appearanceProfile) error
}

type profileTitleSource func(context.Context, model.Role) (rank int, honors, titles []string, err error)
type profileChampionSource func(context.Context, model.Role) (bool, error)

type appearanceService struct {
	rules    *AppearanceRules
	store    appearanceRepository
	titles   profileTitleSource
	champion profileChampionSource
}

func (s *Service) WithAppearanceProfile(rules *AppearanceRules, store appearanceRepository, titles profileTitleSource, champion profileChampionSource) *Service {
	s.appearance = &appearanceService{rules, store, titles, champion}
	return s
}

func (s *Service) AppearanceChoices(ctx context.Context, role model.Role) (AppearanceChoices, error) {
	if s.appearance == nil {
		return AppearanceChoices{}, ErrUnavailable
	}
	var result AppearanceChoices
	err := s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		profile, changed, err := s.refreshAppearance(tx, state)
		if err != nil {
			return err
		}
		if changed {
			if err := s.appearance.store.SaveAppearance(tx, role, profile); err != nil {
				return err
			}
		}
		result = AppearanceChoices{profile.AppearanceSelection, appearanceOptions(s.appearance.rules.frames, profile.Earned),
			appearanceOptions(s.appearance.rules.titles, profile.Earned)}
		return nil
	})
	return result, err
}

func appearanceOptions(rules []appearanceRule, earned map[string]bool) []AppearanceOption {
	options := make([]AppearanceOption, len(rules))
	for i, rule := range rules {
		options[i] = AppearanceOption{rule.ID, rule.Name, rule.Condition, earned[rule.ID]}
	}
	return options
}

func hasAppearanceRule(rules []appearanceRule, id string) bool {
	return slices.ContainsFunc(rules, func(rule appearanceRule) bool { return rule.ID == id })
}

func (s *Service) SetAppearance(ctx context.Context, role model.Role, requestID string, update AppearanceUpdate) (AppearanceSelection, error) {
	if !validRequest(requestID) || update.FrameID == nil && update.TitleID == nil {
		return AppearanceSelection{}, ErrInvalid
	}
	if s.appearance == nil {
		return AppearanceSelection{}, ErrUnavailable
	}
	rules := s.appearance.rules
	if update.FrameID != nil && !hasAppearanceRule(rules.frames, *update.FrameID) ||
		update.TitleID != nil && *update.TitleID != "" && !hasAppearanceRule(rules.titles, *update.TitleID) {
		return AppearanceSelection{}, ErrInvalid
	}
	raw, err := json.Marshal(update)
	if err != nil {
		return AppearanceSelection{}, err
	}
	fingerprint := sha256.Sum256(append([]byte("profile.appearance\x00"), raw...))
	var result AppearanceSelection
	err = s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		previous, found, err := s.repo.Command(tx, role, requestID)
		if err != nil {
			return err
		}
		if found {
			if previous.Fingerprint != fingerprint || previous.Appearance == nil {
				return ErrRequestConflict
			}
			result = *previous.Appearance
			return nil
		}
		profile, changed, err := s.refreshAppearance(tx, state)
		if err != nil {
			return err
		}
		selection := profile.AppearanceSelection
		if update.FrameID != nil {
			selection.FrameID = *update.FrameID
		}
		if update.TitleID != nil {
			selection.TitleID = *update.TitleID
		}
		if !profile.Earned[selection.FrameID] || selection.TitleID != "" && !profile.Earned[selection.TitleID] {
			return ErrUnavailable
		}
		if changed || profile.AppearanceSelection != selection {
			profile.AppearanceSelection = selection
			if err := s.appearance.store.SaveAppearance(tx, role, profile); err != nil {
				return err
			}
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		result = selection
		return s.repo.PutCommand(tx, role, requestID, commandReceipt{ID: id, Fingerprint: fingerprint, Appearance: &result})
	})
	if err != nil {
		return AppearanceSelection{}, err
	}
	return result, nil
}

func (s *Service) refreshAppearance(ctx context.Context, state State) (appearanceProfile, bool, error) {
	profile, err := s.appearance.store.LoadAppearance(ctx, state.Role)
	if err != nil {
		return appearanceProfile{}, false, err
	}
	previous := profile.AppearanceSelection
	if profile.Earned == nil {
		profile.Earned = make(map[string]bool)
	}
	changed := false
	earn := func(id string, qualified bool) {
		if qualified && !profile.Earned[id] {
			profile.Earned[id], changed = true, true
		}
	}
	earn(defaultProfileFrame, true)
	earn("campaign", state.MainClears >= 80)
	if !profile.Earned["imperial"] {
		eligible, err := s.appearance.champion(ctx, state.Role)
		if err != nil {
			return appearanceProfile{}, false, err
		}
		earn("imperial", eligible)
	}
	rank, honors, titles, err := s.appearance.titles(ctx, state.Role)
	if err != nil {
		return appearanceProfile{}, false, err
	}
	for _, rule := range s.appearance.rules.titles {
		if profile.Earned[rule.ID] {
			continue
		}
		switch rule.source {
		case "honor":
			earn(rule.ID, slices.Contains(honors, rule.ID))
		case "item":
			known := slices.Contains(titles, rule.ID)
			if !known {
				balance, err := s.assets.Balance(ctx, state.Role, rule.ID)
				if err != nil {
					return appearanceProfile{}, false, err
				}
				known = balance > 0
			}
			earn(rule.ID, known)
		default:
			earn(rule.ID, rule.rank > 0 && rank >= rule.rank || rule.vip > 0 && state.VIP >= rule.vip)
		}
	}
	if !profile.Earned[profile.FrameID] || !hasAppearanceRule(s.appearance.rules.frames, profile.FrameID) {
		profile.FrameID = defaultProfileFrame
	}
	if !profile.Earned[profile.TitleID] || !hasAppearanceRule(s.appearance.rules.titles, profile.TitleID) {
		profile.TitleID = ""
	}
	return profile, changed || previous != profile.AppearanceSelection, nil
}
