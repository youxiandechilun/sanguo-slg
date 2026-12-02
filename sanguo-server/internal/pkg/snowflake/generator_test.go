package snowflake

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestSnowflakeRestartAndWorkers(t *testing.T) {
	var high [MaxNode + 1]int64
	reserve := func(_ context.Context, node uint16, minimum int64) (int64, int64, error) {
		first := max(minimum, high[node]+1)
		high[node] = first + reservationWindow - 1
		return first, high[node], nil
	}
	now := time.UnixMilli(epoch + 5000)
	makeWorker := func(node uint16) *Generator {
		t.Helper()
		g, err := New(node, func() time.Time { return now }, reserve)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	first := makeWorker(20)
	var previous int64
	for i := 0; i < 5000; i++ {
		if i == 100 {
			now = now.Add(-time.Second)
		}
		id, err := first.Next()
		if err != nil || id <= previous || id>>12&MaxNode != 20 {
			t.Fatalf("id=%d previous=%d err=%v", id, previous, err)
		}
		previous = id
	}
	restarted, err := makeWorker(20).Next()
	if err != nil || restarted <= previous {
		t.Fatalf("restart reused an earlier window: id=%d previous=%d err=%v", restarted, previous, err)
	}
	other, err := makeWorker(21).Next()
	if err != nil || other == restarted || other>>12&MaxNode != 21 {
		t.Fatalf("different node: %d %v", other, err)
	}
}

func TestSnowflakeConcurrentUniqueness(t *testing.T) {
	g, err := New(7, func() time.Time { return time.UnixMilli(epoch + 10) }, func(_ context.Context, _ uint16, start int64) (int64, int64, error) {
		return start, start + reservationWindow - 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	values := make(chan int64, 8192)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1024; j++ {
				id, err := g.Next()
				if err != nil {
					t.Error(err)
					return
				}
				values <- id
			}
		}()
	}
	wg.Wait()
	close(values)
	seen := make(map[int64]struct{}, len(values))
	for id := range values {
		if _, exists := seen[id]; exists {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = struct{}{}
	}
}
