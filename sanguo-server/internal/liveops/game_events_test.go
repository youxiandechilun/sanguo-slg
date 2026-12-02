package liveops

import (
	"context"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/model"
)

type activityEventCapture struct {
	role  model.Role
	id    string
	at    time.Time
	facts []model.ActivityFact
}

func (s *activityEventCapture) RecordActivity(_ context.Context, role model.Role, id string, at time.Time, facts []model.ActivityFact) error {
	s.role, s.id, s.at, s.facts = role, id, at, slices.Clone(facts)
	return nil
}

func TestGameEventRecorderForwardsOpenMetricsAndLegacyProgress(t *testing.T) {
	var received activityEventCapture
	recorder := (&GameEventRecorder{}).WithActivitySink(&received)
	role := model.Role{ServerID: 2, OriginServerID: 1, RoleID: 42}
	at := time.Unix(1764585300, 0)
	event := model.GameEvent{ID: "fixture", At: at,
		Progress:   []model.ProgressFact{{Metric: "main_clear", Amount: 3, Subject: "stage"}},
		Activities: []model.ActivityFact{{Metric: "recharge_fen", Amount: -600, Subject: "jade_6"}},
	}
	if err := recorder.recordActivities(context.Background(), role, event, at); err != nil {
		t.Fatal(err)
	}
	want := []model.ActivityFact{
		{Metric: "main_clear", Amount: 3, Subject: "stage"},
		{Metric: "recharge_fen", Amount: -600, Subject: "jade_6"},
	}
	if received.role != role || received.id != event.ID || !received.at.Equal(at) || !slices.Equal(received.facts, want) {
		t.Fatalf("forwarded event %+v", received)
	}
}
