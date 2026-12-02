package liveops

import (
	"context"

	"sanguo-server/internal/model"
)

func (s *Commercial) LifetimePaidFen(ctx context.Context, role model.Role) (int64, error) {
	profile, err := s.repo.Profile(ctx, role)
	return profile.PaidFen, err
}
