package imperial

import (
	"context"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

func (s *Service) ApplicationRedPoint(ctx context.Context, state account.State, _ time.Time) (int, error) {
	if state.LegionID <= 0 {
		return 0, nil
	}
	return s.repo.PendingApplicationCount(ctx, state.ServerID, state.LegionID, state.RoleID)
}

func (s *Service) WithApplicationInvalidator(changed func(context.Context, model.Role)) {
	s.applicationChanged = changed
}

func (s *Service) markApplicationRole(ctx context.Context, role model.Role) {
	if s.applicationChanged != nil {
		s.applicationChanged(ctx, role)
	}
}

func (s *Service) markLegionApplications(ctx context.Context, server, legion int64) error {
	if s.applicationChanged == nil || legion <= 0 {
		return nil
	}
	// The configured roster is bounded and has at most one leader and one deputy.
	roster, err := s.repo.Members(ctx, Legion{ServerID: server, ID: legion}, s.rules.legion.MergedCapacity)
	if err != nil {
		return err
	}
	for _, member := range roster {
		if member.Office >= deputyRole {
			s.markApplicationRole(ctx, member.Role)
		}
	}
	return nil
}
