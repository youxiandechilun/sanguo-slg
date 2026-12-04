package sandtable

import (
	"context"
	"errors"
	"fmt"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
)

func (s *Service) Tick(ctx context.Context, server int64, at time.Time) error {
	if server <= 0 {
		return ErrInvalid
	}
	window := s.rules.Window(at)
	var result error
	if !at.Before(window.Start) {
		if err := s.prepare(ctx, server, window); err != nil {
			result = errors.Join(result, err)
		}
	}
	maps, err := s.repo.ActiveMaps(ctx, server, window.Week)
	if err != nil {
		return errors.Join(result, err)
	}
	for _, key := range maps {
		err := s.repo.Within(ctx, func(tx context.Context) error {
			state, err := s.loadWorldMap(tx, key)
			if err != nil {
				return err
			}
			if state.Settled || at.Unix() < state.Start {
				return nil
			}
			if _, err := s.advance(tx, state, at.Unix()); err != nil {
				return err
			}
			return s.saveWorldMap(tx, state)
		})
		if err != nil {
			result = errors.Join(result, err)
		}
	}
	return errors.Join(result, s.deliver(ctx, server))
}

func (s *Service) prepare(ctx context.Context, server int64, w Window) error {
	return s.repo.Within(ctx, func(tx context.Context) error {
		week, err := s.repo.Week(tx, server, w.Week, false)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil || week.Prepared {
			return err
		}
		count, err := s.repo.SignupCount(tx, server, w.Week)
		if err != nil {
			return err
		}
		if count < s.rules.config.Registration.Min {
			week.Prepared, week.Cancelled = true, true
			if err := s.cancel(tx, server, w.Week); err != nil {
				return err
			}
			return s.repo.SaveWeek(tx, week)
		}
		maxHumans := s.rules.config.Registration.Max
		week.Shards = (count-1)/maxHumans + 1
		_, roster := s.catalog()
		for number := 1; number <= week.Shards; number++ {
			key := MapKey{Server: server, Week: w.Week, Number: number}
			tickets, err := s.repo.ShardSignups(tx, server, w.Week, number, week.Shards)
			if err != nil {
				return err
			}
			if len(tickets) < s.rules.config.Registration.Min || len(tickets) > maxHumans {
				return ErrConflict
			}
			ids := make([]int64, 0, len(tickets))
			for i := range tickets {
				t := &tickets[i]
				latest, err := s.formations.Capture(tx, t.Role, formation.Sandtable)
				if err != nil && !errors.Is(err, formation.ErrNotReady) {
					return err
				}
				if err == nil {
					t.Signup, err = makeSignup(t.Role, t.Name, latest)
					if err != nil {
						return err
					}
				}
				ids = append(ids, t.ID)
			}
			state := s.rules.newMap(key, w, tickets, roster)
			s.refreshBandits(state, state.Start)
			state.NextBandits = state.Start + s.rules.config.Bandits.Refresh*60
			if err := s.repo.CreateMap(tx, state); err != nil {
				return err
			}
			if err := s.repo.Assign(tx, key, ids); err != nil {
				return err
			}
		}
		week.Prepared = true
		return s.repo.SaveWeek(tx, week)
	})
}

func (s *Service) cancel(ctx context.Context, server int64, week int) error {
	rows, err := s.repo.Signups(ctx, server, week, 0, SeatCount)
	if err != nil {
		return err
	}
	for _, row := range rows {
		entry := Delivery{Role: row.Role, Key: fmt.Sprintf("sandtable:%d:%d:cancel", server, week), Subject: "九州沙盘报名人数不足，本期取消", Mail: true}
		if err := s.repo.Enqueue(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) settle(ctx context.Context, state *ShardState) error {
	for _, row := range standings(state, s.rules.config.Score.Minimum) {
		grants := s.rules.rankGrants(row.Rank)
		if len(grants) == 0 {
			continue
		}
		for _, p := range state.Seats {
			if p.Role.RoleID != row.RoleID {
				continue
			}
			entry := Delivery{MapID: state.ID, Role: p.Role, Key: rankDeliveryKey(state.ID), Subject: "九州沙盘赛季排名奖励", Grants: grants, Mail: true, Ranked: true}
			if err := s.repo.Enqueue(ctx, entry); err != nil {
				return err
			}
			if s.events != nil {
				key := fmt.Sprintf("%d:%d", state.ID, p.Role.RoleID)
				event := model.GameEvent{ID: model.EventKey("sandtable.season.finish", key), At: time.Unix(state.End, 0), Progress: []model.ProgressFact{{Metric: "sandtable_event_finishes", Amount: 1}}}
				if err := s.events.RecordGameEvent(ctx, p.Role, event); err != nil {
					return err
				}
			}
			break
		}
	}
	state.Settled = true
	return nil
}
