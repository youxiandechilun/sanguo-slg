package liveops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type openingTitleWriter func(context.Context, model.Role, []string) error
type openingTitleEvidence func(context.Context, model.Role, string) ([]inventory.Delta, bool, error)

func (s *Commercial) WithOpeningRankTitles(write openingTitleWriter, evidence openingTitleEvidence) *Commercial {
	s.rankTitles, s.rankTitleEvidence = write, evidence
	return s
}

func (s *Commercial) titleIDs(grants []inventory.Delta) []string {
	var titles []string
	for _, grant := range grants {
		if grant.Amount > 0 && s.rules.items[grant.Asset].Kind == "title" {
			titles = append(titles, grant.Asset)
		}
	}
	return titles
}

func (s *Commercial) grantOpeningRankTitles(ctx context.Context, role model.Role, grants []inventory.Delta) error {
	titles := s.titleIDs(grants)
	if len(titles) == 0 {
		return nil
	}
	if s.rankTitles == nil {
		return fmt.Errorf("opening rank titles have no growth writer")
	}
	return s.rankTitles(ctx, role, titles)
}

func (s *Commercial) backfillOpeningRankTitles(ctx context.Context, w rechargeWindow) error {
	if s.rankTitles == nil || s.rankTitleEvidence == nil {
		return nil
	}
	repair := w.Key + ":titles"
	var complete bool
	err := s.repo.Within(ctx, func(tx context.Context) error {
		var err error
		complete, err = s.repo.LockSettlement(tx, w.Server, repair)
		return err
	})
	if err != nil || complete {
		return err
	}
	frozen, found, err := s.repo.FrozenRanking(ctx, w.Server, w.Key)
	if err != nil {
		return err
	}
	if !found {
		slog.WarnContext(ctx, "opening rank titles: historical board has no frozen ranking", "server_id", w.Server, "period", w.Key)
		return s.repo.MarkSettlement(ctx, w.Server, repair)
	}
	for _, row := range frozen {
		issued, err := s.repo.Bucket(ctx, row.Role, w.Key, "rank")
		if err != nil {
			return err
		}
		if issued == 0 {
			continue
		}
		if err := s.restoreOpeningRankTitle(ctx, w, row.Role); err != nil {
			return err
		}
	}
	return s.repo.MarkSettlement(ctx, w.Server, repair)
}

func (s *Commercial) restoreOpeningRankTitle(ctx context.Context, w rechargeWindow, original model.Role) error {
	grants, found, err := s.rankTitleEvidence(ctx, original, commercialKey(w.Key, "rank"))
	if err != nil {
		return err
	}
	if !found {
		slog.WarnContext(ctx, "opening rank titles: historical rank delivery is missing", "period", w.Key,
			"origin_server_id", original.OriginServerID, "role_id", original.RoleID)
		return nil
	}
	if len(s.titleIDs(grants)) == 0 {
		return nil
	}
	role, err := s.repo.CurrentRole(ctx, original.OriginServerID, original.RoleID)
	if errors.Is(err, ErrCommercialMissing) {
		slog.WarnContext(ctx, "opening rank titles: historical recipient is not routable", "period", w.Key,
			"origin_server_id", original.OriginServerID, "role_id", original.RoleID)
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.Within(ctx, func(tx context.Context) error {
		if err := s.repo.LockRole(tx, role); err != nil {
			return err
		}
		return s.grantOpeningRankTitles(tx, role, grants)
	})
}
