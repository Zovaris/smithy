//go:build harness

package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/store"
)

// seedSessions writes n sessions to a fresh store, each started, with four messages and a status.
func seedSessions(tb testing.TB, n int) *store.Store {
	tb.Helper()
	st, err := store.Open(filepath.Join(tb.TempDir(), "s.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { st.Close() })
	tx, err := st.DB().Begin()
	if err != nil {
		tb.Fatal(err)
	}
	ins, err := tx.Prepare(`INSERT INTO events (time, kind, session, data) VALUES (?, ?, ?, ?)`)
	if err != nil {
		tb.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	put := func(i int, kind, id string, v any) {
		b, _ := json.Marshal(v)
		if _, err := ins.Exec(base.Add(time.Duration(i)*time.Second).Format(time.RFC3339Nano), kind, id, string(b)); err != nil {
			tb.Fatal(err)
		}
	}
	for i := range n {
		id := fmt.Sprintf("s%05d", i)
		put(i, KindSessionStarted, id, Session{ID: id, Agent: "claude", Dir: fmt.Sprintf("/p/%d", i%5), Title: fmt.Sprintf("task %d", i)})
		for j := range 4 {
			role := map[bool]string{true: "user", false: "agent"}[j%2 == 0]
			put(i, KindSessionMessage, id, map[string]string{"role": role, "text": fmt.Sprintf("message %d of session %d with some words in it", j, i)})
		}
		put(i, KindSessionStatus, id, map[string]string{"status": StatusDone})
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
	return st
}

func benchStart(b *testing.B, n int) {
	st := seedSessions(b, n)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := New(st, testToken, nil, nil); err != nil {
			b.Fatal(err)
		}
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	sv, _ := New(st, testToken, nil, nil)
	runtime.GC()
	runtime.ReadMemStats(&after)
	b.ReportMetric(float64(after.HeapAlloc-before.HeapAlloc)/1e6, "MB-live")
	runtime.KeepAlive(sv)
}

func BenchmarkDaemonStart1k(b *testing.B)  { benchStart(b, 1000) }
func BenchmarkDaemonStart10k(b *testing.B) { benchStart(b, 10000) }

func benchList(b *testing.B, n int, query string) {
	st := seedSessions(b, n)
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		b.Fatal(err)
	}
	h := sv.Handler()
	b.ReportAllocs()
	for b.Loop() {
		req := httptest.NewRequest("GET", "/v1/sessions"+query, nil)
		req.Host = "127.0.0.1"
		req.Header.Set("Authorization", "Bearer "+testToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("status %d", w.Code)
		}
	}
}

func BenchmarkListSessionsPage1k(b *testing.B)  { benchList(b, 1000, "?limit=50") }
func BenchmarkListSessionsPage10k(b *testing.B) { benchList(b, 10000, "?limit=50") }
func BenchmarkListSessionsAll10k(b *testing.B)  { benchList(b, 10000, "") }

// BenchmarkEventsBacklog is a client resuming the events topic from the start: 1200 stored
// events of 200 Codex sessions.
func BenchmarkEventsBacklog(b *testing.B) {
	st := seedSessions(b, 200)
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		b.Fatal(err)
	}
	sv.mu.Lock()
	for _, l := range sv.sessions {
		l.s.Agent = "codex"
	}
	sv.mu.Unlock()
	h := sv.Hub()
	b.ReportAllocs()
	for b.Loop() {
		if items, ok := h.Backlog(TopicEvents, 0); !ok || len(items) != 1200 {
			b.Fatalf("backlog %d %v", len(items), ok)
		}
	}
}
