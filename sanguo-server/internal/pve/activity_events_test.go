package pve

import (
	"context"
	"slices"
	"testing"

	"sanguo-server/internal/model"
)

type pveEventCollector struct{ events []model.GameEvent }

func (s *pveEventCollector) RecordGameEvent(_ context.Context, _ model.Role, event model.GameEvent) error {
	s.events = append(s.events, event)
	return nil
}

func TestPVEEmitsOnlyNewAuthoritativeProgress(t *testing.T) {
	srv, state, _, role := campaignFixture(t)
	events := &pveEventCollector{}
	srv.WithGameEvents(events)
	ctx := context.Background()
	fight := Command{Mode: campaignMode, Action: "fight", Stage: 1, RequestID: "lost-fight"}
	state.failed = true
	if _, err := srv.Execute(ctx, role, fight); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Execute(ctx, role, fight); err != nil {
		t.Fatal(err)
	}
	if len(events.events) != 1 || !slices.Equal(events.events[0].Progress, []model.ProgressFact{{Metric: "formation_battle", Amount: 1}}) {
		t.Fatalf("lost replay progress = %+v", events.events)
	}
	if !slices.Equal(events.events[0].Activities, []model.ActivityFact{{Metric: "battle_finish", Amount: 1, Subject: "pve_main"}}) {
		t.Fatalf("lost battle facts %+v", events.events[0].Activities)
	}
	fight.RequestID = "won-fight"
	state.failed = false
	if _, err := srv.Execute(ctx, role, fight); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Execute(ctx, role, Command{Mode: campaignMode, Action: "sweep", Stage: 1, Count: 2, RequestID: "sweep"}); err != nil {
		t.Fatal(err)
	}
	if len(events.events) != 3 || events.events[1].ID == events.events[2].ID ||
		!slices.Contains(events.events[1].Progress, model.ProgressFact{Metric: "main_clear", Amount: 1}) ||
		!slices.Equal(events.events[2].Progress, []model.ProgressFact{{Metric: "main_sweep", Amount: 2}}) {
		t.Fatalf("settlement progress = %+v", events.events)
	}
	if !slices.Contains(events.events[1].Activities, model.ActivityFact{Metric: "battle_win", Amount: 1, Subject: "pve_main"}) || len(events.events[2].Activities) != 0 {
		t.Fatalf("win and sweep battle facts = %+v", events.events)
	}
}
