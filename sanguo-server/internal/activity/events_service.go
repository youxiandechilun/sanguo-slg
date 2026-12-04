package activity

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"sanguo-server/internal/model"
)

type eventTally struct {
	operator string
	amount   int64
}

func (s *Service) RecordActivity(ctx context.Context, role model.Role, eventID string, at time.Time, facts []model.ActivityFact) error {
	now := s.now()
	if at.IsZero() {
		at = now
	}
	return s.record(ctx, role, eventID, at, now, facts)
}

func (s *Service) record(ctx context.Context, role model.Role, eventID string, at, now time.Time, facts []model.ActivityFact) error {
	catalog, pinned := ctx.Value(activityCatalogKey{}).(*Catalog)
	if !pinned {
		catalog = s.catalog.Load()
	}
	matches, err := catalog.tallies(at, now, facts)
	if err != nil || len(matches) == 0 {
		return err
	}
	if !validRole(role) || !validKey(eventID) || at.After(now) || len(facts) > 1024 {
		return ErrInvalid
	}
	canonical := slices.Clone(facts)
	slices.SortFunc(canonical, func(a, b model.ActivityFact) int {
		if n := cmp.Compare(a.Metric, b.Metric); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Subject, b.Subject); n != 0 {
			return n
		}
		return cmp.Compare(a.Amount, b.Amount)
	})
	fingerprint, err := digestJSON(canonical)
	if err != nil {
		return err
	}
	return s.repo.WithRole(ctx, role, func(tx context.Context, opened time.Time) error {
		updates := make(map[stateKey]map[string]eventTally, len(matches))
		for index, changes := range matches {
			def := catalog.activities[index].def
			if window, open := def.Cycle.window(now, opened); open && !at.Before(window.Start) && at.Before(window.End) {
				updates[stateKey{def.ID, window.Key}] = changes
			}
		}
		if len(updates) == 0 {
			return nil
		}
		prior, found, err := s.repo.EventReceipt(tx, role, eventID)
		if err != nil {
			return err
		}
		if found {
			if prior != fingerprint {
				return ErrConflict
			}
			return nil
		}
		states, err := s.repo.LoadStates(tx, role, sortedStateKeys(updates))
		if err != nil {
			return err
		}
		day := businessDay(at)
		for key, changes := range updates {
			state := states[key]
			if err := applyTallies(&state, changes, day); err != nil {
				return fmt.Errorf("update activity %q: %w", key.ActivityID, err)
			}
			states[key] = state
		}
		if err := s.repo.SaveStates(tx, role, states, now); err != nil {
			return err
		}
		return s.repo.SaveEventReceipt(tx, role, eventID, fingerprint, at)
	})
}

func (c *Catalog) tallies(at, now time.Time, facts []model.ActivityFact) (map[int]map[string]eventTally, error) {
	var matches map[int]map[string]eventTally
	for _, fact := range facts {
		for _, sub := range c.byMetric[fact.Metric] {
			rule := sub.rule
			if rule.Subject != "" && rule.Subject != fact.Subject {
				continue
			}
			if fact.Amount == 0 || rule.Operator == "max" && fact.Amount < 0 ||
				rule.Operator == "count" && fact.Amount < max(1, rule.MinEventAmount) {
				continue
			}
			def := c.activities[sub.index].def
			if def.Cycle.Type != "open_days" && !def.Cycle.sameOpenCycle(at, now, time.Time{}) {
				continue
			}
			if matches == nil {
				matches = make(map[int]map[string]eventTally)
			}
			changes := matches[sub.index]
			if changes == nil {
				changes = make(map[string]eventTally)
				matches[sub.index] = changes
			}
			change := changes[rule.key]
			change.operator = rule.Operator
			switch rule.Operator {
			case "count":
				change.amount = 1
			case "max":
				change.amount = max(change.amount, fact.Amount)
			default:
				var err error
				change.amount, err = addInt64(change.amount, fact.Amount)
				if err != nil {
					return nil, err
				}
			}
			changes[rule.key] = change
		}
	}
	return matches, nil
}

func applyTallies(state *playerState, changes map[string]eventTally, day int64) error {
	if state.Aggregates == nil {
		state.Aggregates = make(map[string]aggregate, len(changes))
	}
	for key, change := range changes {
		next := state.Aggregates[key]
		var err error
		switch change.operator {
		case "max":
			next.Value = max(next.Value, change.amount)
		case "distinct_days":
			if next.Days == nil {
				next.Days = make(map[int64]int64)
			}
			next.Days[day], err = addInt64(next.Days[day], change.amount)
			if next.Days[day] == 0 {
				delete(next.Days, day)
			}
		default:
			next.Value, err = addInt64(next.Value, change.amount)
		}
		if err != nil {
			return err
		}
		state.Aggregates[key] = next
	}
	return nil
}
