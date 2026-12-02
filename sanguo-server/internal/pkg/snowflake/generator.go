package snowflake

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	epoch             = 1735689600000 // 2025-01-01 UTC
	millisecondLimit  = 1<<41 - 1
	sequenceLimit     = 1<<12 - 1
	MaxNode           = 1<<10 - 1
	reservationWindow = 1024
)

// Reserve returns the inclusive bounds of a unique timestamp range for the node.
type Reserve func(ctx context.Context, node uint16, minimum int64) (first, last int64, err error)

type Generator struct {
	mu        sync.Mutex
	node      uint16
	now       func() time.Time
	reserve   Reserve
	lastMS    int64
	windowEnd int64
	sequence  int64
}

func New(node uint16, now func() time.Time, reserve Reserve) (*Generator, error) {
	if node > MaxNode || now == nil || reserve == nil {
		return nil, errors.New("invalid snowflake configuration")
	}
	return &Generator{node: node, now: now, reserve: reserve}, nil
}

func (g *Generator) Next() (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	instant := g.now().UnixMilli() - epoch
	if instant < 1 || instant > millisecondLimit {
		return 0, errors.New("system clock outside snowflake range")
	}
	millis := max(instant, g.lastMS)
	if millis == g.lastMS && g.sequence == sequenceLimit {
		millis++
	}
	if millis > millisecondLimit {
		return 0, errors.New("snowflake timestamp exhausted")
	}
	if millis > g.windowEnd {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		first, last, err := g.reserve(ctx, g.node, millis)
		if err != nil {
			return 0, err
		}
		if first < millis || last < first || last > millisecondLimit {
			return 0, errors.New("invalid snowflake reservation")
		}
		millis, g.windowEnd = first, last
	}
	if millis == g.lastMS {
		g.sequence++
	} else {
		g.lastMS, g.sequence = millis, 0
	}
	return millis<<22 | int64(g.node)<<12 | g.sequence, nil
}
