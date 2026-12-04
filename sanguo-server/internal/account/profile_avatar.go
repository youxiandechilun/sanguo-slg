package account

import (
	"context"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/model"
)

const generalAvatarPrefix = "general_"

type AvatarOption struct {
	ID        string `json:"id"`
	GeneralID int    `json:"general_id,omitempty"`
}

type AvatarChoices struct {
	Avatar  string         `json:"avatar"`
	Options []AvatarOption `json:"options"`
}

type avatarWriter interface {
	SetAvatar(context.Context, model.Role, string) error
}

type avatarRoster func(context.Context, model.Role) ([]int, error)

func (s *Service) WithAvatarProfile(writer avatarWriter, roster avatarRoster) *Service {
	s.avatars, s.roster = writer, roster
	return s
}

func parseAvatar(raw, defaultAvatar string) (AvatarOption, error) {
	if raw == defaultAvatar {
		return AvatarOption{ID: defaultAvatar}, nil
	}
	// Old role cards may store a decimal general ID without the prefix.
	id, err := strconv.ParseUint(strings.TrimPrefix(raw, generalAvatarPrefix), 10, 31)
	if err != nil || id == 0 {
		return AvatarOption{}, ErrInvalid
	}
	return AvatarOption{ID: generalAvatarPrefix + strconv.FormatUint(id, 10), GeneralID: int(id)}, nil
}

func (s *Service) AvatarChoices(ctx context.Context, role model.Role) (AvatarChoices, error) {
	if s.roster == nil {
		return AvatarChoices{}, ErrUnavailable
	}
	defaultAvatar := s.rules.character.Avatar
	var result AvatarChoices
	err := s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		generals, err := s.roster(tx, role)
		if err != nil {
			return err
		}
		result.Avatar = defaultAvatar
		selected, err := parseAvatar(state.Avatar, defaultAvatar)
		if err == nil && (selected.GeneralID == 0 || slices.Contains(generals, selected.GeneralID)) {
			result.Avatar = selected.ID
		}
		slices.Sort(generals)
		result.Options = make([]AvatarOption, 0, 1+len(generals))
		result.Options = append(result.Options, AvatarOption{ID: defaultAvatar})
		for _, general := range slices.Compact(generals) {
			result.Options = append(result.Options, AvatarOption{ID: generalAvatarPrefix + strconv.Itoa(general), GeneralID: general})
		}
		return nil
	})
	return result, err
}

func (s *Service) SetAvatar(ctx context.Context, role model.Role, requestID, raw string) (RoleCard, error) {
	if !validRequest(requestID) || len(raw) > 32 {
		return RoleCard{}, ErrInvalid
	}
	if s.avatars == nil || s.roster == nil {
		return RoleCard{}, ErrUnavailable
	}
	avatar, err := parseAvatar(raw, s.rules.character.Avatar)
	if err != nil {
		return RoleCard{}, err
	}
	fingerprint := sha256.Sum256([]byte("profile.avatar\x00" + raw))
	var result RoleCard
	err = s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		prior, found, err := s.repo.Command(tx, role, requestID)
		if err != nil {
			return err
		}
		if found {
			if prior.Fingerprint != fingerprint || prior.AvatarRole == nil {
				return ErrRequestConflict
			}
			result = *prior.AvatarRole
			return nil
		}
		if avatar.GeneralID != 0 {
			generals, err := s.roster(tx, role)
			if err != nil {
				return err
			}
			if !slices.Contains(generals, avatar.GeneralID) {
				return ErrUnavailable
			}
		}
		if state.Avatar != avatar.ID {
			if err := s.avatars.SetAvatar(tx, role, avatar.ID); err != nil {
				return err
			}
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		result = state.RoleCard
		result.Avatar = avatar.ID
		return s.repo.PutCommand(tx, role, requestID, commandReceipt{ID: id, Fingerprint: fingerprint, AvatarRole: &result})
	})
	if err != nil {
		return RoleCard{}, err
	}
	return result, nil
}
