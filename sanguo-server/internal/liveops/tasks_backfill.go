package liveops

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/model"
)

type VerifiedTaskHistorySource interface {
	ReadVerifiedTasks(context.Context, model.Role) (VerifiedTaskHistory, error)
}

type VerifiedTaskHistory struct {
	TowerHighest   int
	Generals       []VerifiedTaskGeneral
	StratagemTypes []int
}

type VerifiedTaskGeneral struct {
	ID, Level, EquippedStratagem int
	EquipmentSlots               []string
}

type taskSubject struct {
	metric  TaskMetric
	subject string
}

type taskSubjectImporter interface {
	ImportTaskSubjects(context.Context, model.Role, []taskSubject) ([]taskSubject, error)
}

func (s *TaskService) WithVerifiedHistory(source VerifiedTaskHistorySource) *TaskService {
	s.history = source
	return s
}

// Backfill only on an independent status/claim. Live event ingress must retain
// priority for its own newly acquired subject and current-day action credit.
func (s *TaskService) backfill(ctx context.Context, role model.Role, p *taskProfile, at time.Time) (bool, error) {
	if s.history == nil || p.VerifiedHistoryImported {
		return false, nil
	}
	history, err := s.history.ReadVerifiedTasks(ctx, role)
	if err != nil {
		return false, err
	}
	subjects := s.historySubjects(history)
	fresh, err := s.importTaskSubjects(ctx, role, subjects)
	if err != nil {
		return false, err
	}
	opening := !p.Closed && at.Unix() < p.EndUnix
	s.observe(p, "tower_highest_floor", int64(history.TowerHighest), true, opening)
	counts := make(map[TaskMetric]int64, 5)
	for _, row := range fresh {
		counts[row.metric]++
	}
	deltas := make(map[TaskMetric]taskDelta, 7)
	for metric, value := range counts {
		switch metric {
		case "first_obtain_general":
			putDelta(deltas, "owned_generals", value, false)
			s.rules.routeTaskDelta(deltas, metric, value)
		case "first_equip_stratagem_per_general":
			s.rules.routeTaskDelta(deltas, metric, value)
		case "owned_stratagems", "distinct_generals_leveled", "equipped_slots":
			putDelta(deltas, metric, value, false)
		}
	}
	for metric, value := range deltas {
		s.observe(p, metric, value.amount, value.gauge, opening)
	}
	p.VerifiedHistoryImported = true
	return true, nil
}

func (s *TaskService) historySubjects(history VerifiedTaskHistory) []taskSubject {
	subjects := make([]taskSubject, 0, len(history.Generals)+len(history.StratagemTypes))
	for _, hero := range history.Generals {
		id := strconv.Itoa(hero.ID)
		if !s.rules.generals[id] {
			continue
		}
		subjects = append(subjects, taskSubject{"first_obtain_general", id})
		if hero.Level > 1 {
			subjects = append(subjects, taskSubject{"distinct_generals_leveled", id})
		}
		if key := strconv.Itoa(hero.EquippedStratagem); s.rules.stratagems[key] {
			subjects = append(subjects, taskSubject{"first_equip_stratagem_per_general", id}, taskSubject{"owned_stratagems", key})
		}
		for _, slot := range hero.EquipmentSlots {
			if taskKey(slot, 32) {
				subjects = append(subjects, taskSubject{"equipped_slots", id + ":" + slot})
			}
		}
	}
	for _, id := range history.StratagemTypes {
		key := strconv.Itoa(id)
		if s.rules.stratagems[key] {
			subjects = append(subjects, taskSubject{"owned_stratagems", key})
		}
	}
	slices.SortFunc(subjects, func(a, b taskSubject) int {
		if metric := strings.Compare(string(a.metric), string(b.metric)); metric != 0 {
			return metric
		}
		return strings.Compare(a.subject, b.subject)
	})
	return slices.Compact(subjects)
}

func (s *TaskService) importTaskSubjects(ctx context.Context, role model.Role, subjects []taskSubject) ([]taskSubject, error) {
	if len(subjects) == 0 {
		return nil, nil
	}
	if repo, ok := s.repo.(taskSubjectImporter); ok {
		return repo.ImportTaskSubjects(ctx, role, subjects)
	}
	var fresh []taskSubject
	for _, row := range subjects {
		inserted, err := s.repo.NewTaskSubject(ctx, role, row.metric, row.subject)
		if err != nil {
			return nil, err
		}
		if inserted {
			fresh = append(fresh, row)
		}
	}
	return fresh, nil
}
