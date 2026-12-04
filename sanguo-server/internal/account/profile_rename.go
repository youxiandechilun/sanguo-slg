package account

import (
	"context"
	"crypto/sha256"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type nicknameWriter interface {
	SetNickname(context.Context, model.Role, string, string) error
}

func (s *Service) WithNicknameWriter(writer nicknameWriter) *Service {
	s.nicknames = writer
	return s
}

func (s *Service) RenameRole(ctx context.Context, role model.Role, requestID, raw string) (RoleCard, error) {
	if !validRequest(requestID) {
		return RoleCard{}, ErrInvalid
	}
	if s.nicknames == nil {
		return RoleCard{}, ErrUnavailable
	}
	nickname, key, err := s.rules.nickname(raw)
	if err != nil {
		return RoleCard{}, err
	}
	fingerprint := sha256.Sum256([]byte("profile.rename\x00" + raw))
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
			if prior.Fingerprint != fingerprint || prior.RenamedRole == nil {
				return ErrRequestConflict
			}
			result = *prior.RenamedRole
			return nil
		}
		if state.Nickname == nickname {
			return ErrUnavailable
		}
		if err := s.nicknames.SetNickname(tx, role, nickname, key); err != nil {
			return err
		}
		cost := s.rules.character.RenameCost
		move := []inventory.Delta{{Asset: cost.ItemID, Amount: -cost.Quantity}}
		if err := s.assets.ApplyWithReason(tx, role, assetRequest("rename", requestID), "account.profile.rename", move); err != nil {
			return err
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		result = state.RoleCard
		result.Nickname = nickname
		return s.repo.PutCommand(tx, role, requestID, commandReceipt{ID: id, Fingerprint: fingerprint, RenamedRole: &result})
	})
	if err != nil {
		return RoleCard{}, err
	}
	return result, nil
}
