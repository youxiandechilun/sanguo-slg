package monitoring

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
	"time"
)

type Dependencies struct {
	GameDB        *sql.DB
	PingRedis     func(context.Context) error
	PendingOutbox func(context.Context) (int64, error)
}

func (c *Collector) Route(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var mysql, redis uint64
		var outbox int64
		var outboxErr error
		var checks sync.WaitGroup
		checks.Add(3)
		go func() {
			defer checks.Done()
			if deps.GameDB.PingContext(ctx) == nil {
				mysql = 1
			}
		}()
		go func() {
			defer checks.Done()
			if deps.PingRedis(ctx) == nil {
				redis = 1
			}
		}()
		go func() {
			defer checks.Done()
			outbox, outboxErr = deps.PendingOutbox(ctx)
		}()
		checks.Wait()

		var b bytes.Buffer
		sample(&b, "sanguo_game_mysql_up", "gauge", "Whether the game MySQL pool answered a ping.", mysql)
		sample(&b, "sanguo_game_redis_up", "gauge", "Whether the game Redis client answered a ping.", redis)
		outboxAvailable := uint64(0)
		if outboxErr == nil {
			outboxAvailable = 1
			sample(&b, "sanguo_game_chat_outbox_pending", "gauge", "Unpublished chat and announcement entries in the shared outbox.", uint64(outbox))
		}
		sample(&b, "sanguo_game_chat_outbox_available", "gauge", "Whether the outbox backlog query succeeded.", outboxAvailable)
		sample(&b, "sanguo_game_stream_connections", "gauge", "Open game stream connections in this process.", uint64(c.streams.Load()))
		sample(&b, "sanguo_game_process_start_time_seconds", "gauge", "Unix time at collector startup.", uint64(c.startedAt.Unix()))
		writePool(&b, deps.GameDB.Stats())
		writeRuntime(&b)
		writeHistograms(&b, &c.http, "sanguo_game_http_duration_seconds", "Game requests and stream handoff latency.", "route")
		writeHistograms(&b, &c.jobs, "sanguo_game_schedule_duration_seconds", "Scheduled game job runs and durations.", "job")
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b.Bytes())
	}
}

func writePool(b *bytes.Buffer, pool sql.DBStats) {
	sample(b, "sanguo_game_mysql_open_connections", "gauge", "Open game MySQL connections.", uint64(pool.OpenConnections))
	sample(b, "sanguo_game_mysql_in_use_connections", "gauge", "In-use game MySQL connections.", uint64(pool.InUse))
	sample(b, "sanguo_game_mysql_wait_total", "counter", "Game MySQL pool connection waits.", uint64(pool.WaitCount))
	family(b, "sanguo_game_mysql_wait_seconds_total", "counter", "Cumulative game MySQL pool wait time.")
	fmt.Fprintf(b, "sanguo_game_mysql_wait_seconds_total %.9f\n", pool.WaitDuration.Seconds())
}

func writeRuntime(b *bytes.Buffer) {
	values := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/heap/allocs:objects"}, {Name: "/sched/goroutines:goroutines"}}
	metrics.Read(values)
	sample(b, "sanguo_game_go_heap_object_bytes", "gauge", "Bytes occupied by allocated heap objects.", values[0].Value.Uint64())
	sample(b, "sanguo_game_go_allocated_bytes_total", "counter", "Cumulative heap bytes allocated.", values[1].Value.Uint64())
	sample(b, "sanguo_game_go_allocated_objects_total", "counter", "Cumulative heap objects allocated.", values[2].Value.Uint64())
	sample(b, "sanguo_game_go_goroutines", "gauge", "Current number of Go goroutines.", values[3].Value.Uint64())
}

func family(b *bytes.Buffer, name, kind, help string) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

func sample(b *bytes.Buffer, name, kind, help string, value uint64) {
	family(b, name, kind, help)
	fmt.Fprintf(b, "%s %d\n", name, value)
}

func writeHistograms(b *bytes.Buffer, values *sync.Map, metric, help, key string) {
	var labels []series
	values.Range(func(k, _ any) bool {
		labels = append(labels, k.(series))
		return true
	})
	slices.SortFunc(labels, func(a, b series) int {
		if result := strings.Compare(a.name, b.name); result != 0 {
			return result
		}
		return strings.Compare(a.outcome, b.outcome)
	})
	if len(labels) == 0 {
		return
	}
	family(b, metric, "histogram", help)
	for _, label := range labels {
		stored, _ := values.Load(label)
		h := stored.(*histogram)
		h.mu.Lock()
		buckets, count, duration := h.buckets, h.total, h.seconds
		h.mu.Unlock()
		prefix := fmt.Sprintf("%s=%q,outcome=%q", key, label.name, label.outcome)
		var cumulative uint64
		for i, max := range latencyBuckets {
			cumulative += buckets[i]
			fmt.Fprintf(b, "%s_bucket{%s,le=\"%g\"} %d\n", metric, prefix, max.Seconds(), cumulative)
		}
		fmt.Fprintf(b, "%s_bucket{%s,le=\"+Inf\"} %d\n", metric, prefix, count)
		fmt.Fprintf(b, "%s_count{%s} %d\n%s_sum{%s} %.9f\n", metric, prefix, count, metric, prefix, duration)
	}
}
