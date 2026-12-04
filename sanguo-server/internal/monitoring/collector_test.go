package monitoring

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestGameMonitoringKeepsWebsocketAndBoundsRouteLabels(t *testing.T) {
	collector := New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /game/{role}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	ready, closed := make(chan struct{}), make(chan struct{})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer close(closed)
		defer ws.Close()
		close(ready)
		_, _, _ = ws.ReadMessage()
	})
	server := httptest.NewServer(collector.Wrap(mux))
	defer server.Close()
	for _, path := range []string{"/game/private-identifier-32?key=secret", "/missing-private-path"} {
		resp, err := server.Client().Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusNotFound {
			t.Fatalf("unexpected status: %d", resp.StatusCode)
		}
	}
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("stream handshake was not observed")
	}
	if n := collector.streams.Load(); n != 1 {
		t.Errorf("active streams=%d", n)
	}
	var b bytes.Buffer
	writeHistograms(&b, &collector.http, "test_duration", "Test metrics.", "route")
	for _, want := range []string{`test_duration_count{route="GET /game/{role}",outcome="4xx"} 1`,
		`test_duration_count{route="GET /stream",outcome="upgrade"} 1`, `test_duration_count{route="unmatched",outcome="4xx"} 1`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(b.String(), "private-") || strings.Contains(b.String(), "secret") {
		t.Fatalf("request details leaked in labels: %s", b.String())
	}
	ws.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("stream remained open")
	}
}

func TestScheduleHistogramReportsErrorsAndFixedBuckets(t *testing.T) {
	collector := New()
	collector.ObserveJob("settlement", 20*time.Millisecond, nil)
	collector.ObserveJob("settlement", 5*time.Second, errors.New("private failure details"))
	var b bytes.Buffer
	writeHistograms(&b, &collector.jobs, "test_duration", "Test metrics.", "job")
	for _, want := range []string{`test_duration_bucket{job="settlement",outcome="ok",le="0.005"} 0`,
		`test_duration_bucket{job="settlement",outcome="ok",le="0.02"} 1`, `test_duration_count{job="settlement",outcome="error"} 1`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(b.String(), "private failure details") {
		t.Fatal("job error text leaked in labels")
	}
}

type emptyResponse struct {
	header http.Header
}

func (w *emptyResponse) Header() http.Header       { return w.header }
func (*emptyResponse) Write(p []byte) (int, error) { return len(p), nil }
func (*emptyResponse) WriteHeader(int)             {}

func BenchmarkGameHTTPObservation(b *testing.B) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/game/v1/snapshot", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, candidate := range []struct {
		name string
		path http.Handler
	}{{"baseline", mux}, {"monitored", New().Wrap(mux)}} {
		b.Run(candidate.name, func(b *testing.B) {
			w := &emptyResponse{header: make(http.Header)}
			r := httptest.NewRequest(http.MethodPost, "/api/game/v1/snapshot", nil)
			candidate.path.ServeHTTP(w, r)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				candidate.path.ServeHTTP(w, r)
			}
		})
	}
}
