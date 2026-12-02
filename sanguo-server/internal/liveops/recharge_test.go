package liveops

import (
	"context"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/pkg/clock"
)

func TestRechargeWindowsFreezeRotationAndSelectOneDayFiveMetric(t *testing.T) {
	s, m, now := commerceFixture(t)
	ctx := context.Background()
	open := clock.DayStart(m.source.OpenedAt)
	d8 := open.AddDate(0, 0, 7)
	*now = d8.AddDate(0, 0, 9*7+1)
	windows, err := s.rankWindows(ctx, m.source.ServerID, *now)
	if err != nil {
		t.Fatal(err)
	}
	if !windows[0].Start.Equal(open) || !windows[0].End.Equal(d8) || !windows[0].Ready.Equal(d8.Add(24*time.Hour)) {
		t.Fatalf("opening window %+v", windows[0])
	}
	cash := make([]rechargeWindow, 0)
	for _, w := range windows {
		if w.Board == weeklyRecharge {
			cash = append(cash, w)
		}
		if w.Contest == 5 && w.Metric != "tower_highest_floor" {
			t.Fatal("fallback is not scoped to the whole server")
		}
	}
	if len(cash) != 10 || !slices.Equal(cash[0].Featured, cash[9].Featured) ||
		slices.Equal(cash[0].Featured, cash[1].Featured) {
		t.Fatalf("weekly rotation %+v", cash)
	}
	gameFive := open.AddDate(0, 0, 4)
	if err := s.RecordContest(ctx, m.source.Role, "sandtable_final_active", "frozen-season", 1, gameFive, false); err != nil {
		t.Fatal(err)
	}
	mergeAt := now.Add(-time.Hour)
	if err := s.OpenMergedBoard(ctx, m.source.ServerID, 52, mergeAt); err != nil {
		t.Fatal(err)
	}
	windows, err = s.rankWindows(ctx, m.source.ServerID, *now)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range windows {
		if w.Contest == 5 && w.Metric != "sandtable_score" {
			t.Fatal("active final did not replace the tower metric")
		}
		if w.Board == mergedRecharge && (!w.Start.Equal(mergeAt) || len(w.Featured) != 3 || w.Key != mergedRecharge+":52") {
			t.Fatalf("merge window %+v", w)
		}
	}
	gold := 0
	for _, item := range s.rules.items {
		if item.Kind == "general" && item.Quality == "gold" {
			gold++
		}
	}
	if gold != 24 {
		t.Fatalf("gold roster coverage %d", gold)
	}
}

func TestMergedSourceKeepsOriginalPeriodAndLateCutoff(t *testing.T) {
	cutover := time.Date(2026, 12, 7, 5, 0, 0, 0, clock.Location())
	original := rechargeWindow{Server: 1001, Key: "weekly_recharge_rank:20261203", Board: weeklyRecharge, Metric: paidMetric,
		Start: cutover.AddDate(0, 0, -4), End: cutover.AddDate(0, 0, 3), Ready: cutover.AddDate(0, 0, 4)}
	closeAt, ok := cutCommercialWindow(original, cutover)
	if !ok || closeAt.Key != original.Key || closeAt.Server != original.Server ||
		!closeAt.End.Equal(cutover) || !closeAt.Ready.Equal(cutover.Add(24*time.Hour)) {
		t.Fatalf("effective original-source period %+v", closeAt)
	}
	original.End = cutover.Add(-time.Hour)
	original.Ready = original.End.Add(24 * time.Hour)
	unchanged, ok := cutCommercialWindow(original, cutover)
	if !ok || !unchanged.End.Equal(original.End) || !unchanged.Ready.Equal(original.Ready) {
		t.Fatalf("closed period moved %+v", unchanged)
	}
	original.Start = cutover
	if _, ok := cutCommercialWindow(original, cutover); ok {
		t.Fatal("source activity started at or after cutover")
	}
}
