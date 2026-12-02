package liveops

import (
	"context"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/pkg/clock"
)

func taskBadge(status RedPointStatus, key string) int {
	for _, group := range status.Groups {
		for _, leaf := range group.Children {
			if leaf.Key == key {
				return leaf.Count
			}
		}
	}
	return -1
}

func TestRedPointsIgnoreOldObservationsAndWrapAtMidnight(t *testing.T) {
	s, _, now, role := taskFixture(t)
	ctx := context.Background()
	origin := *now
	event := TaskEvent{ID: "login-daily", Progress: fullActivity(), RedPoints: []RedPointUpdate{{Key: "mail_unread", Count: 2}}}
	if err := s.Record(ctx, role, event); err != nil {
		t.Fatal(err)
	}
	start, err := s.RedPoints(ctx, role)
	if err != nil || taskBadge(start, "mail_unread") != 2 || taskBadge(start, "daily_chests") != 5 {
		t.Fatalf("badges %+v %v", start, err)
	}
	if err := s.Record(ctx, role, event); err != nil {
		t.Fatal(err)
	}
	if duplicate, err := s.RedPoints(ctx, role); err != nil || duplicate.Version != start.Version {
		t.Fatalf("duplicate event bumped version: %+v %v", duplicate, err)
	}
	if err := s.Record(ctx, role, TaskEvent{ID: "stale-badge", At: origin.Add(-time.Minute), RedPoints: []RedPointUpdate{{Key: "mail_unread", Count: 7}}}); err != nil {
		t.Fatal(err)
	}
	if stale, err := s.RedPoints(ctx, role); err != nil || stale.Version != start.Version || taskBadge(stale, "mail_unread") != 2 {
		t.Fatalf("stale absolute badge overwrote count: %+v %v", stale, err)
	}
	*now = clock.DayStart(*now).AddDate(0, 0, 1)
	after, err := s.RedPoints(ctx, role)
	if err != nil || after.Version <= start.Version || taskBadge(after, "daily_chests") != 0 || taskBadge(after, "mail_unread") != 2 {
		t.Fatalf("midnight badges %+v %v", after, err)
	}
}

func TestRegisteredRedPointInvalidatesAndRechecks(t *testing.T) {
	s, _, now, role := taskFixture(t)
	ctx := context.Background()
	count, reads := 2, 0
	if err := s.RegisterRedPointSource("mail_unread", 15*time.Second, func(_ context.Context, state account.State, _ time.Time) (int, error) {
		if state.Role != role {
			t.Fatalf("wrong badge owner %+v", state.Role)
		}
		reads++
		return count, nil
	}); err != nil {
		t.Fatal(err)
	}
	read := func(count, calls int) RedPointStatus {
		t.Helper()
		out, err := s.RedPoints(ctx, role)
		if err != nil || taskBadge(out, "mail_unread") != count || reads != calls {
			t.Fatalf("status %+v, reads %d, err %v", out, reads, err)
		}
		return out
	}
	first := read(2, 1)
	count = 1
	if cached := read(2, 1); cached.Version != first.Version {
		t.Fatalf("cache hit changed version %d -> %d", first.Version, cached.Version)
	}
	s.InvalidateRedPoint(ctx, role, "mail_unread")
	second := read(1, 2)
	if second.Version <= first.Version {
		t.Fatalf("claim did not change version %d -> %d", first.Version, second.Version)
	}
	s.InvalidateRedPoint(ctx, role, "mail_unread")
	if duplicate := read(1, 3); duplicate.Version != second.Version {
		t.Fatalf("unchanged count changed version %d -> %d", second.Version, duplicate.Version)
	}
	count = 0
	*now = now.Add(16 * time.Second)
	if remote := read(0, 4); remote.Version <= second.Version {
		t.Fatalf("expired observation did not change version %d -> %d", second.Version, remote.Version)
	}
}
