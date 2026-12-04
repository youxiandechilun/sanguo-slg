package arena

import (
	"context"
	"errors"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
)

func (s *Service) WithFriendMirror(resolve func(context.Context, model.Role, int64) (model.Role, error)) *Service {
	s.friendMirror = resolve
	return s
}

func (s *Service) spar(ctx context.Context, role model.Role, cmd Command, hash [32]byte) (Result, error) {
	if cmd.Target <= 0 {
		return Result{}, ErrInvalid
	}
	if s.friendMirror == nil {
		return Result{}, ErrLocked
	}
	opponent, err := s.friendMirror(ctx, role, cmd.Target)
	if err != nil {
		return s.failedChallenge(ctx, role, cmd, hash, err)
	}
	out, err := s.fight(ctx, role, opponent, true)
	if errors.Is(err, formation.ErrNotReady) || errors.Is(err, formation.ErrNotFound) {
		err = ErrLocked
	}
	if err != nil {
		return s.failedChallenge(ctx, role, cmd, hash, err)
	}
	out.SparRequestID = cmd.RequestID
	err = s.repo.Within(ctx, func(tx context.Context) error {
		if err := s.repo.LockRole(tx, role); err != nil {
			return err
		}
		prior, exists, err := s.prior(tx, role, cmd.RequestID, hash)
		if err != nil || exists {
			out = prior
			return err
		}
		// Social writes also lock this role before changing the relation.
		current, err := s.friendMirror(tx, role, cmd.Target)
		if err != nil {
			return err
		}
		if current != opponent {
			return ErrSparForbidden
		}
		return s.repo.SaveReceipt(tx, role, cmd.RequestID, hash, out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}
