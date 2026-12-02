package game

import (
	"context"
	"log/slog"
	"time"

	"sanguo-server/internal/pkg/clock"
)

type Job struct {
	Name string
	Run  func(context.Context, time.Time) error
}

const (
	defaultScheduleInterval = time.Minute
	maxScheduleRun          = 45 * time.Second
)

// RunSchedules runs one startup pass, then one pass per interval, until ctx is
// cancelled. Jobs share a clock sample for the pass and honor their context.
// A slow job cannot overlap a later pass.
func RunSchedules(ctx context.Context, interval time.Duration, now func() time.Time, jobs []Job) {
	if len(jobs) == 0 || ctx.Err() != nil {
		return
	}
	if interval <= 0 {
		interval = defaultScheduleInterval
	}
	if now == nil {
		now = clock.Now
	}
	timeout := min(interval, maxScheduleRun)
	runSchedulePass(ctx, now(), timeout, jobs)
	if ctx.Err() != nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			runSchedulePass(ctx, now(), timeout, jobs)
		}
	}
}

func runSchedulePass(ctx context.Context, at time.Time, timeout time.Duration, jobs []Job) {
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		if job.Run == nil {
			continue
		}
		work, cancel := context.WithTimeout(ctx, timeout)
		err := job.Run(work, at)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "game schedule job failed", "job", job.Name, "err", err)
		}
	}
}
