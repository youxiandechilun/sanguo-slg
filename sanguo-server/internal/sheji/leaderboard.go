package sheji

import (
	"context"

	"sanguo-server/internal/model"
)

// Leaderboard uses the same occupied-city accrual and final settlement as the
// domain rank endpoint. Reading the public board does not grant access to play.
func (s *Service) Leaderboard(ctx context.Context, role model.Role, selected int) (Result, error) {
	now := s.now().UTC()
	current := s.rules.currentWeek(now)
	if selected != 0 {
		if _, err := weekStart(selected); err != nil || selected > current {
			return Result{}, ErrInvalid
		}
	}
	if err := s.ensureSeason(ctx, role.ServerID, now); err != nil {
		return Result{}, err
	}
	return s.read(ctx, role, 0, Command{Action: "rank", Week: selected}, current, now, now)
}
