package sheji

import (
	"context"
	"errors"
	"fmt"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
)

func (s *Service) changeOwn(ctx context.Context, role model.Role, cmd Command, hash [32]byte, week int, at, opened time.Time) (Result, error) {
	var out Result
	err := s.repo.Within(ctx, func(tx context.Context) error {
		if err := s.checkWeek(tx, role.ServerID, week, at); err != nil {
			return err
		}
		if err := s.repo.LockRole(tx, role); err != nil {
			return err
		}
		if result, found, err := s.prior(tx, role, cmd.RequestID, hash); err != nil || found {
			out = result
			return err
		}
		city, err := s.owned(tx, role)
		if err != nil {
			return err
		}
		if city.ID == 0 || cmd.City > 0 && cmd.City != city.ID {
			return ErrNotFound
		}
		city, err = s.repo.City(tx, role.ServerID, city.ID, true)
		if err != nil {
			return err
		}
		if city.Owner != role || cmd.Version != nil && *cmd.Version != city.Version {
			return ErrConflict
		}
		now := s.now().UTC().Truncate(time.Second)
		if s.rules.currentWeek(now) != week {
			return ErrConflict
		}
		out.Week = week
		switch cmd.Action {
		case "claim", "leave":
			out.Rewards, err = s.settleCity(tx, &city, week, now, opened, false)
			if err != nil {
				return err
			}
			out.Outcome = "claim"
			if cmd.Action == "leave" {
				next, err := s.nextVersion()
				if err != nil {
					return err
				}
				city = City{ID: city.ID, Tier: city.Tier, ScoreRate: city.ScoreRate, Version: next}
				out.Outcome = "leave"
			}
		case "defend":
			// A defense change is safe while the city is protected. The original
			// protection, fatigue and rare-drop clocks continue uninterrupted.
			if !now.Before(city.Shield) {
				return ErrConflict
			}
			snapshot, err := s.teams.Capture(tx, role, formation.Sheji)
			if err != nil {
				return err
			}
			city.Version, err = s.nextVersion()
			if err != nil {
				return err
			}
			city.Defense = &snapshot
			out.Outcome = "defend"
		default:
			return ErrInvalid
		}
		if err := s.repo.PutCity(tx, role.ServerID, city); err != nil {
			return err
		}
		if s.events != nil && cmd.Action == "claim" && len(out.Rewards) > 0 {
			event := model.GameEvent{ID: model.EventKey("sheji.claim", cmd.RequestID), At: now, Progress: []model.ProgressFact{{Metric: "city_income_claim", Amount: 1}}}
			if err := s.events.RecordGameEvent(tx, role, event); err != nil {
				return err
			}
		}
		view := s.view(city, now, opened)
		out.City = &view
		return s.repo.PutReceipt(tx, role, cmd.RequestID, hash, out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

// SettleDue freezes the prior week at its Monday cutoff, creates reward mail,
// and clears the map before admitting the next week's challenges.
func (s *Service) SettleDue(ctx context.Context, serverID int64, now time.Time) error {
	if serverID <= 0 {
		return ErrInvalid
	}
	server, err := s.servers.Server(ctx, serverID)
	if err != nil {
		return err
	}
	return s.settleWeek(ctx, serverID, now, server.OpenedAt)
}

// ClearForMerge uses the same occupation ledger keys as a normal rollover or claim.
func (s *Service) ClearForMerge(ctx context.Context, serverID int64, batchID string, at time.Time) error {
	if serverID <= 0 || batchID == "" || at.IsZero() {
		return ErrInvalid
	}
	server, err := s.servers.Server(ctx, serverID)
	if err != nil {
		return err
	}
	return s.repo.Within(ctx, func(tx context.Context) error {
		if err := s.settleWeek(tx, serverID, at, server.OpenedAt); err != nil {
			return err
		}
		week, err := s.repo.Season(tx, serverID, writeSeason)
		if err != nil {
			return err
		}
		cities, err := s.repo.Cities(tx, serverID, true)
		if err != nil {
			return err
		}
		for i := range cities {
			if _, err := s.settleCity(tx, &cities[i], week, at.UTC().Truncate(time.Second), server.OpenedAt, true); err != nil {
				return err
			}
		}
		revision, err := s.nextVersion()
		if err != nil {
			return err
		}
		return s.repo.ClearCities(tx, serverID, revision)
	})
}

func (s *Service) settleWeek(ctx context.Context, serverID int64, now, opened time.Time) error {
	current := s.rules.currentWeek(now)
	return s.repo.Within(ctx, func(tx context.Context) error {
		active, err := s.repo.Season(tx, serverID, writeSeason)
		if errors.Is(err, ErrNotFound) {
			return s.repo.Init(tx, serverID, current, s.rules.cities)
		}
		if err != nil {
			return err
		}
		if active >= current {
			return nil
		}
		start, err := weekStart(active)
		if err != nil {
			return err
		}
		cutoff := start.AddDate(0, 0, 7).UTC()
		cities, err := s.repo.Cities(tx, serverID, true)
		if err != nil {
			return err
		}
		for i := range cities {
			if _, err := s.settleCity(tx, &cities[i], active, cutoff, opened, true); err != nil {
				return err
			}
		}
		if err := s.sendWeeklyRanks(tx, serverID, active); err != nil {
			return err
		}
		revision, err := s.nextVersion()
		if err != nil {
			return err
		}
		if err := s.repo.ClearCities(tx, serverID, revision); err != nil {
			return err
		}
		return s.repo.SetWeek(tx, serverID, current)
	})
}

func (s *Service) sendWeeklyRanks(ctx context.Context, serverID int64, week int) error {
	const pageSize = 100
	for offset := 0; ; offset += pageSize {
		rows, err := s.repo.StandingPage(ctx, serverID, week, offset, pageSize)
		if err != nil {
			return err
		}
		for _, standing := range rows {
			grants := grantsForRank(s.rules.Ranks, standing.Rank)
			if len(grants) == 0 {
				return ErrInvalid
			}
			key := fmt.Sprintf("sheji.rank:%d", week)
			if err := s.mail.EnqueueRanked(ctx, standing.Role, key, "社稷百城周榜奖励", grants); err != nil {
				return err
			}
			if err := s.repo.MarkRank(ctx, standing.Role, week, standing.Rank); err != nil {
				return err
			}
		}
		if len(rows) < pageSize {
			return nil
		}
	}
}
