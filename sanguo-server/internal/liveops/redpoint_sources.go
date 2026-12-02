package liveops

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type RedPointReader func(context.Context, account.State, time.Time) (int, error)

type redPointSource struct {
	read          RedPointReader
	recheckAfter  time.Duration
	invalidations [256]atomic.Int64
}

// RegisterRedPointSource binds a source at startup. A zero interval reads the
// current value on each status request for time-window rules such as meals.
func (s *TaskService) RegisterRedPointSource(key string, interval time.Duration, read RedPointReader) error {
	if !s.rules.dots.Allowed[key] || key == "daily_chests" || key == "liveops_claim" || interval < 0 || read == nil || s.redSources[key] != nil {
		return fmt.Errorf("invalid red point source %q", key)
	}
	if s.redSources == nil {
		s.redSources = make(map[string]*redPointSource)
	}
	s.redSources[key] = &redPointSource{read: read, recheckAfter: interval}
	return nil
}

func (r *redPointSource) invalidation(role model.Role) *atomic.Int64 {
	// Snowflake low bits repeat across milliseconds, so use the time bits too.
	id := uint64(role.RoleID)
	index := (id ^ (id >> 12) ^ (id >> 22) ^ (id >> 30)) % uint64(len(r.invalidations))
	return &r.invalidations[index]
}

// InvalidateRedPoint queues an in-process invalidation after transaction commit.
// Shared slots bound memory. A collision only causes another indexed read.
func (s *TaskService) InvalidateRedPoint(ctx context.Context, role model.Role, key string) {
	source := s.redSources[key]
	if source == nil || source.recheckAfter == 0 {
		return
	}
	dbtx.AfterCommit(ctx, func() {
		stamp := s.now().UnixNano() + 1
		dirty := source.invalidation(role)
		for previous := dirty.Load(); !dirty.CompareAndSwap(previous, max(stamp, previous+1)); previous = dirty.Load() {
		}
	})
}

func (s *TaskService) refreshExternalBadges(ctx context.Context, state account.State, at time.Time, dots *taskRedState) (checked, changed bool, err error) {
	if len(s.redSources) == 0 {
		return false, false, nil
	}
	stamp := at.UnixNano()
	for key, source := range s.redSources {
		dirty := source.invalidation(state.Role).Load()
		previous := dots.SourceChecked[key]
		if source.recheckAfter > 0 && dots.SourceServer == state.Role.ServerID && previous != 0 && dirty <= previous && stamp-previous < int64(source.recheckAfter) {
			continue
		}
		count, err := source.read(ctx, state, at)
		if err != nil {
			return false, false, fmt.Errorf("read red point %s: %w", key, err)
		}
		if dots.External[key] != count {
			dots.External[key] = count
			changed = true
		}
		if source.recheckAfter > 0 {
			dots.SourceChecked = ensureTaskMap(dots.SourceChecked)
			dots.SourceChecked[key] = max(stamp, dirty)
			checked = true
		}
	}
	dots.SourceServer = state.Role.ServerID
	return checked, changed, nil
}
