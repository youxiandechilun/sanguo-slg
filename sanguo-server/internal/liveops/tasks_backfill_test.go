package liveops

import (
	"context"
	"sanguo-server/internal/model"
	"testing"
)

type taskHistoryFixture struct {
	input VerifiedTaskHistory
	reads int
}

func (h *taskHistoryFixture) ReadVerifiedTasks(context.Context, model.Role) (VerifiedTaskHistory, error) {
	h.reads++
	return h.input, nil
}

func TestVerifiedTaskBackfillIsOnceAndNeverCreditsActivity(t *testing.T) {
	s, m, _, role := taskFixture(t)
	ctx := context.Background()
	m.unique["first_obtain_general:3401"] = true
	m.unique["owned_stratagems:101"] = true
	m.profile.Life = map[TaskMetric]int64{"owned_generals": 1, "owned_stratagems": 1, "tower_highest_floor": 71}
	history := &taskHistoryFixture{input: VerifiedTaskHistory{TowerHighest: 90, StratagemTypes: []int{101, 102, 102, 999999}, Generals: []VerifiedTaskGeneral{
		{ID: 3401, Level: 10, EquippedStratagem: 101, EquipmentSlots: []string{"weapon", "weapon"}},
		{ID: 3201, Level: 1}, {ID: 3201, Level: 1}, {ID: 999999, Level: 100, EquippedStratagem: 102},
	}}}
	s.WithVerifiedHistory(history)
	for range [2]struct{}{} {
		if _, err := s.Status(ctx, role); err != nil {
			t.Fatal(err)
		}
	}
	for metric, want := range map[TaskMetric]int64{"owned_generals": 2, "owned_stratagems": 2, "tower_highest_floor": 90, "distinct_generals_leveled": 1, "equipped_slots": 1} {
		if got := m.profile.Life[metric]; got != want {
			t.Errorf("legacy %s = %d, want %d", metric, got, want)
		}
	}
	if history.reads != 1 || m.points != 0 || len(m.days) != 0 || len(m.events) != 0 || m.profile.Opening["tower_highest_floor"] != 90 {
		t.Fatalf("backfill replay, daily effects, or active opening wrong: reads=%d points=%d days=%+v opening=%+v", history.reads, m.points, m.days, m.profile.Opening)
	}
	if err := s.Record(ctx, role, TaskEvent{ID: "replayed-old-roster-fact", Progress: []TaskProgress{{Metric: "first_obtain_general", Amount: 1, Subject: "3201"}}}); err != nil {
		t.Fatal(err)
	}
	if m.profile.Life["owned_generals"] != 2 || m.points != 0 {
		t.Fatal("historical/live overlap counted again")
	}
}

func TestVerifiedTaskBackfillDoesNotReopenExpiredGoals(t *testing.T) {
	s, m, now, role := taskFixture(t)
	m.created = now.AddDate(0, 0, -30)
	s.WithVerifiedHistory(&taskHistoryFixture{input: VerifiedTaskHistory{TowerHighest: 100, Generals: []VerifiedTaskGeneral{{ID: 3401, Level: 5}}}})
	if _, err := s.Status(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	if !m.profile.Closed || m.profile.Life["tower_highest_floor"] != 100 || len(m.profile.Opening) != 0 || len(m.mail) != 0 || m.points != 0 {
		t.Fatalf("expired opening changed claims or lost durable achievement: %+v", m.profile)
	}
}
