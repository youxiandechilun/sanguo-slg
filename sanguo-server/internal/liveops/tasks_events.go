package liveops

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"sanguo-server/internal/model"
)

type taskDelta struct {
	amount int64
	gauge  bool
}

func canonicalTaskEvent(event TaskEvent) TaskEvent {
	event.At = event.At.UTC()
	event.Progress = slices.Clone(event.Progress)
	slices.SortFunc(event.Progress, func(a, b TaskProgress) int {
		if metric := strings.Compare(string(a.Metric), string(b.Metric)); metric != 0 {
			return metric
		}
		if subject := strings.Compare(a.Subject, b.Subject); subject != 0 {
			return subject
		}
		if a.Amount < b.Amount {
			return -1
		}
		if a.Amount > b.Amount {
			return 1
		}
		return 0
	})
	event.RedPoints = slices.Clone(event.RedPoints)
	slices.SortFunc(event.RedPoints, func(a, b RedPointUpdate) int { return strings.Compare(a.Key, b.Key) })
	return event
}

func (s *TaskService) validateTaskEvent(event TaskEvent) error {
	if !taskKey(event.ID, 128) || len(event.Progress) > 64 || len(event.RedPoints) > len(s.rules.dots.Allowed) ||
		len(event.Progress)+len(event.RedPoints) == 0 {
		return ErrTaskInvalid
	}
	for _, row := range event.Progress {
		if _, ok := s.rules.routes[row.Metric]; !ok || row.Amount <= 0 || len(row.Subject) > 64 {
			return ErrTaskInvalid
		}
		switch row.Metric {
		case "first_obtain_general", "first_equip_stratagem_per_general":
			if !s.rules.generals[row.Subject] {
				return ErrTaskInvalid
			}
		case "general_level_up":
			if row.Subject != "" && !s.rules.generals[row.Subject] {
				return ErrTaskInvalid
			}
		case "first_equip_slot":
			id, slot, ok := strings.Cut(row.Subject, ":")
			if !ok || !s.rules.generals[id] || !taskKey(slot, 32) {
				return ErrTaskInvalid
			}
		case "observe_owned_stratagem", "owned_stratagems":
			if row.Metric == "observe_owned_stratagem" || row.Subject != "" {
				if !s.rules.stratagems[row.Subject] {
					return ErrTaskInvalid
				}
			}
		case "login_days", "lifetime_activity_points", "claimed_activity_chests", "distinct_generals_leveled":
			return ErrTaskInvalid
		}
	}
	pre := ""
	for _, row := range event.RedPoints {
		if !s.rules.dots.Allowed[row.Key] || row.Key == "daily_chests" || row.Key == "liveops_claim" ||
			row.Count < 0 || row.Count > 1_000_000 || row.Key == pre {
			return ErrTaskInvalid
		}
		pre = row.Key
	}
	return nil
}

// Record uses original role identity and a stable source ID to accept a successful
// operation once, including operations whose delivery happens a later business day.
func (s *TaskService) Record(ctx context.Context, role model.Role, event TaskEvent) error {
	if !taskRole(role) {
		return ErrTaskInvalid
	}
	event = canonicalTaskEvent(event)
	if err := s.validateTaskEvent(event); err != nil {
		return err
	}
	hash, err := hashTaskPayload(event)
	if err != nil {
		return err
	}
	return s.repo.WithTaskRole(ctx, role, func(tx context.Context, created time.Time) error {
		prior, found, err := s.repo.TaskEvent(tx, role, event.ID)
		if err != nil {
			return err
		}
		if found {
			if prior != hash {
				return ErrTaskConflict
			}
			return nil
		}
		now := s.now()
		at := event.At
		if at.IsZero() {
			at = now
		}
		if at.Before(created) || at.After(now) {
			return ErrTaskInvalid
		}
		return s.recordNew(tx, role, created, at, now, event, hash)
	})
}

func (s *TaskService) recordNew(ctx context.Context, role model.Role, created, at, now time.Time, event TaskEvent, hash [32]byte) error {
	profile, err := s.profile(ctx, role, created)
	if err != nil {
		return err
	}
	dayKey, currentKey := businessDate(at), businessDate(now)
	day, err := s.day(ctx, role, dayKey)
	if err != nil {
		return err
	}
	deltas, err := s.taskDeltas(ctx, role, event.Progress, day)
	if err != nil {
		return err
	}
	liveOpening := !profile.Closed && at.Unix() < profile.EndUnix
	for metric, row := range deltas {
		s.observe(&profile, metric, row.amount, row.gauge, liveOpening)
	}
	if _, found := deltas["city_hold_seconds"]; found {
		if seconds := profile.Life["city_hold_seconds"]; seconds >= 3600 {
			s.observe(&profile, "city_hold_hours", seconds/3600, true, false)
		}
	}
	if len(deltas) > 0 {
		snap, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return err
		}
		s.observeAccount(&profile, snap, now)
	}
	earned := s.rules.advanceDaily(&day, deltas)
	if earned > 0 {
		s.observe(&profile, "lifetime_activity_points", int64(earned), false, liveOpening)
	}
	if len(deltas) > 0 {
		if err := s.repo.PutTaskDay(ctx, role, dayKey, day); err != nil {
			return err
		}
	}
	externalChanged := false
	// External badges describe current state. Delayed historical events may
	// contribute progress without replacing a current mail or feature badge.
	if dayKey == currentKey {
		for _, row := range event.RedPoints {
			if s.redSources[row.Key] != nil || profile.Dots.ExternalAt[row.Key] > at.UnixMicro() {
				continue
			}
			profile.Dots.ExternalAt[row.Key] = at.UnixMicro()
			if profile.Dots.External[row.Key] == row.Count {
				continue
			}
			profile.Dots.External[row.Key] = row.Count
			externalChanged = true
		}
	}
	if dayKey != currentKey {
		day, err = s.day(ctx, role, currentKey)
		if err != nil {
			return err
		}
	}
	late, err := s.closeOpening(&profile, now)
	if err != nil {
		return err
	}
	s.rules.refreshBadges(&profile, day, taskLocalDay(created, now), externalChanged)
	if err := s.repo.PutTaskProfile(ctx, role, profile); err != nil {
		return err
	}
	if err := s.repo.PutTaskEvent(ctx, role, event.ID, at, hash); err != nil {
		return err
	}
	if err := s.sendLate(ctx, role, created, late); err != nil {
		return err
	}
	if earned > 0 && s.activity != nil {
		return s.activity.CreditActivity(ctx, role, at, taskLedgerKey("activity", event.ID, dayKey), int64(earned))
	}
	return nil
}

func putDelta(values map[TaskMetric]taskDelta, key TaskMetric, amount int64, gauge bool) {
	values[key] = taskDelta{amount: max(values[key].amount, amount), gauge: gauge}
}

func (s *TaskService) taskDeltas(ctx context.Context, role model.Role, inputs []TaskProgress, day taskDaily) (map[TaskMetric]taskDelta, error) {
	deltas := make(map[TaskMetric]taskDelta, len(inputs))
	var generals, leveled, stratagems, items, stratagemEquips int64
	for _, raw := range inputs {
		switch raw.Metric {
		case "login":
			raw.Amount = 1
			if day.Counts["login"] == 0 {
				putDelta(deltas, "login_days", 1, false)
			}
		case "first_obtain_general", "first_equip_stratagem_per_general":
			fresh, err := s.repo.NewTaskSubject(ctx, role, raw.Metric, raw.Subject)
			if err != nil {
				return nil, err
			}
			if !fresh {
				continue
			}
			if raw.Metric == "first_obtain_general" {
				generals++
			} else {
				stratagemEquips++
			}
			continue
		case "general_level_up":
			if raw.Subject != "" {
				fresh, err := s.repo.NewTaskSubject(ctx, role, "distinct_generals_leveled", raw.Subject)
				if err != nil {
					return nil, err
				}
				if fresh {
					leveled++
				}
			}
		case "owned_stratagems", "observe_owned_stratagem":
			if raw.Subject != "" {
				fresh, err := s.repo.NewTaskSubject(ctx, role, "owned_stratagems", raw.Subject)
				if err != nil {
					return nil, err
				}
				if fresh {
					stratagems++
				}
				continue
			}
		case "first_equip_slot":
			fresh, err := s.repo.NewTaskSubject(ctx, role, "equipped_slots", raw.Subject)
			if err != nil {
				return nil, err
			}
			if fresh {
				items++
			}
			continue
		case "city_hold_seconds":
			putDelta(deltas, "city_hold_seconds", raw.Amount, false)
		}
		s.rules.routeTaskDelta(deltas, raw.Metric, raw.Amount)
	}
	if generals > 0 {
		putDelta(deltas, "owned_generals", generals, false)
		s.rules.routeTaskDelta(deltas, "first_obtain_general", generals)
	}
	if stratagemEquips > 0 {
		s.rules.routeTaskDelta(deltas, "first_equip_stratagem_per_general", stratagemEquips)
	}
	if leveled > 0 {
		putDelta(deltas, "distinct_generals_leveled", leveled, false)
	}
	if stratagems > 0 {
		putDelta(deltas, "owned_stratagems", stratagems, false)
	}
	if items > 0 {
		putDelta(deltas, "equipped_slots", items, false)
	}
	return deltas, nil
}

func (r *TaskRules) routeTaskDelta(deltas map[TaskMetric]taskDelta, key TaskMetric, value int64) {
	for _, route := range r.routes[key] {
		amount := int64(math.MaxInt64)
		if value <= amount/route.Multiplier {
			amount = value * route.Multiplier
		}
		putDelta(deltas, route.To, amount, r.gauge[route.To])
	}
}

func (r *TaskRules) advanceDaily(day *taskDaily, values map[TaskMetric]taskDelta) int {
	var gained int
	for key, row := range values {
		goals := r.dailyByMetric[key]
		if len(goals) == 0 {
			continue
		}
		old := day.Counts[key]
		value := taskAdd(old, row.amount)
		if row.gauge {
			value = max(old, row.amount)
		}
		day.Counts[key] = value
		for _, goal := range goals {
			if value >= goal.Target && !day.Done[goal.ID] {
				day.Done[goal.ID] = true
				gained += goal.Points
			}
		}
	}
	day.Points += gained
	return gained
}
