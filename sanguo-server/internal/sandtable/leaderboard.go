package sandtable

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/model"
)

type LeaderboardScope struct {
	Window
	Key          MapKey
	LockedReason string
}

// ResolveLeaderboard requires the original player's real ticket before
// disclosing any shard. Current boards only accept the current logical realm;
// a historical ticket can still point to the role's original realm.
func (s *Service) ResolveLeaderboard(ctx context.Context, role model.Role, at, monday time.Time) (LeaderboardScope, error) {
	if monday.IsZero() {
		monday = at
	}
	window := s.rules.Window(monday)
	scope := LeaderboardScope{Window: window, Key: MapKey{Server: role.ServerID, Week: window.Week}}
	ticket, err := s.repo.Ticket(ctx, role, window.Week)
	if errors.Is(err, ErrNotFound) {
		scope.LockedReason = "not_registered"
		return scope, nil
	}
	if err != nil {
		return scope, err
	}
	if ticket.Server != role.ServerID && window.Week == s.rules.Window(at).Week {
		scope.LockedReason = "not_registered"
		return scope, nil
	}
	if ticket.Shard == 0 {
		scope.LockedReason = "waiting_for_shard"
		return scope, nil
	}
	scope.Key.Server, scope.Key.Number = ticket.Server, ticket.Shard
	return scope, nil
}

func (s *Service) LeaderboardRows(ctx context.Context, scope LeaderboardScope, role model.Role) ([]Standing, bool, error) {
	at := s.now()
	var result []Standing
	var frozen bool
	err := s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.loadWorldMap(tx, scope.Key)
		if err != nil {
			return err
		}
		if findSeat(state, model.Role{ServerID: scope.Key.Server, OriginServerID: role.OriginServerID, RoleID: role.RoleID}) == 0 {
			return ErrNotFound
		}
		if scope.Key.Server == role.ServerID && scope.Key.Week == s.rules.Window(at).Week && !state.Settled && state.Now < at.Unix() {
			if _, err := s.advance(tx, state, at.Unix()); err != nil {
				return err
			}
			if err := s.saveWorldMap(tx, state); err != nil {
				return err
			}
		}
		result, frozen = standings(state, s.rules.config.Score.Minimum), state.Settled
		return nil
	})
	return result, frozen, err
}
