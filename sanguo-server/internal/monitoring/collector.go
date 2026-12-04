package monitoring

import (
	"bufio"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var latencyBuckets = [...]time.Duration{5 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond,
	100 * time.Millisecond, 250 * time.Millisecond, time.Second, 5 * time.Second, 30 * time.Second}

type series struct {
	name    string
	outcome string
}

type histogram struct {
	mu      sync.Mutex
	buckets [len(latencyBuckets) + 1]uint64
	total   uint64
	seconds float64
}

type Collector struct {
	http      sync.Map
	jobs      sync.Map
	streams   atomic.Int64
	startedAt time.Time
}

func New() *Collector {
	return &Collector{startedAt: time.Now()}
}

func observe(m *sync.Map, key series, elapsed time.Duration) {
	stored, exists := m.Load(key)
	if !exists {
		stored, _ = m.LoadOrStore(key, new(histogram))
	}
	h := stored.(*histogram)
	bucket := len(latencyBuckets)
	for i, bound := range latencyBuckets {
		if elapsed <= bound {
			bucket = i
			break
		}
	}
	h.mu.Lock()
	h.buckets[bucket]++
	h.total++
	h.seconds += elapsed.Seconds()
	h.mu.Unlock()
}

func (c *Collector) ObserveJob(name string, elapsed time.Duration, err error) {
	result := "ok"
	if err != nil {
		result = "error"
	}
	observe(&c.jobs, series{name, result}, elapsed)
}

// Wrap labels requests with the registered route pattern and preserves ServeMux dispatch.
func (c *Collector) Wrap(next *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		_, pattern := next.Handler(r)
		// Go 1.22 can return a concrete path for CONNECT redirects.
		if pattern == "" || strings.HasPrefix(pattern, "/") {
			pattern = "unmatched"
		}
		observation := &observedResponse{ResponseWriter: w, pattern: pattern, collector: c, startedAt: startedAt}
		completed := false
		defer func() { observation.finish(completed) }()
		next.ServeHTTP(observation, r)
		completed = true
	})
}

type observedResponse struct {
	http.ResponseWriter
	pattern   string
	collector *Collector
	startedAt time.Time
	status    int
	hijacked  bool
}

func (w *observedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *observedResponse) WriteHeader(status int) {
	w.ResponseWriter.WriteHeader(status)
	if w.status == 0 && status >= 200 {
		w.status = status
	}
}

func (w *observedResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

func (w *observedResponse) Flush() {
	_ = w.FlushError()
}

func (w *observedResponse) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

func (w *observedResponse) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, io, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil && !w.hijacked {
		w.hijacked = true
		w.collector.streams.Add(1)
		w.measure("upgrade")
	}
	return conn, io, err
}

func (w *observedResponse) finish(completed bool) {
	if w.hijacked {
		w.collector.streams.Add(-1)
		return
	}
	outcome := "aborted"
	switch {
	case w.status == 0 && completed, w.status >= 200 && w.status < 300:
		outcome = "2xx"
	case w.status >= 300 && w.status < 400:
		outcome = "3xx"
	case w.status >= 400 && w.status < 500:
		outcome = "4xx"
	case w.status >= 500 && w.status < 600:
		outcome = "5xx"
	}
	w.measure(outcome)
}

func (w *observedResponse) measure(outcome string) {
	observe(&w.collector.http, series{w.pattern, outcome}, time.Since(w.startedAt))
}
