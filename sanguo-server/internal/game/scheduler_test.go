package game

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSchedulerStartupAndRepeatedPasses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	var clockCalls int
	now := func() time.Time {
		instant := start.Add(time.Duration(clockCalls) * time.Minute)
		clockCalls++
		return instant
	}
	var seen []time.Time
	job := func(_ context.Context, at time.Time) error {
		seen = append(seen, at)
		if len(seen) == 4 {
			cancel()
		}
		if len(seen) == 1 {
			return errors.New("transient failure")
		}
		return nil
	}
	RunSchedules(ctx, 10*time.Millisecond, now, []Job{{Name: "first", Run: job}, {Name: "second", Run: job}})
	if len(seen) != 4 || clockCalls != 2 || !seen[0].Equal(start) || !seen[1].Equal(start) ||
		!seen[2].Equal(start.Add(time.Minute)) || !seen[3].Equal(seen[2]) {
		t.Fatalf("schedule observations %v from %d clock samples", seen, clockCalls)
	}
}

func TestSchedulerGivesEveryJobItsOwnDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var slowError, nextError error
	jobs := []Job{{
		Name: "slow",
		Run: func(work context.Context, _ time.Time) error {
			<-work.Done()
			slowError = work.Err()
			return slowError
		},
	}, {
		Name: "following",
		Run: func(work context.Context, _ time.Time) error {
			nextError = work.Err()
			cancel()
			return nil
		},
	}}
	RunSchedules(ctx, 20*time.Millisecond, nil, jobs)
	if !errors.Is(slowError, context.DeadlineExceeded) || nextError != nil {
		t.Fatalf("expected timeout only in the first job: slow=%v following=%v", slowError, nextError)
	}
}
