package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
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
		if items, ok := h.Backlog(TopicEvents, 0, false); !ok || len(items) != 1200 {
			b.Fatalf("backlog %d %v", len(items), ok)
		}
	}
}

// newLoadServer opens a fresh store and a Server with n running sessions (no runner), each with an
// emitter the way runTurn makes one. The sessions are live in sv.sessions, so the event path
// (appendLocked, the store, the hub) runs exactly as it does for a streaming turn.
func newLoadServer(tb testing.TB, n int) (*Server, []*emitter) {
	tb.Helper()
	st, err := store.Open(filepath.Join(tb.TempDir(), "load.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { st.Close() })
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		tb.Fatal(err)
	}
	ems := make([]*emitter, n)
	sv.mu.Lock()
	for i := range n {
		id := fmt.Sprintf("load%05d", i)
		sv.sessions[id] = &live{s: Session{ID: id, Agent: "claude", Dir: fmt.Sprintf("/p/%d", i%5), Title: "load " + id, Status: StatusWorking}}
		ems[i] = &emitter{sv: sv, id: id, l: sv.sessions[id]}
	}
	sv.mu.Unlock()
	return sv, ems
}

const loadChunk = "some streamed reply text, about thirty-odd bytes "

// BenchmarkLoadAppend is one event appended (the store write and the wake) with no streaming.
func BenchmarkLoadAppend(b *testing.B) {
	sv, _ := newLoadServer(b, 1)
	data := map[string]string{"role": "agent", "text": loadChunk}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := sv.Append(KindSessionMessage, "load00000", data); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkLoadText is one streamed text chunk through emitter.Text, the per-token path.
func BenchmarkLoadText(b *testing.B) {
	_, ems := newLoadServer(b, 1)
	e := ems[0]
	b.ReportAllocs()
	for b.Loop() {
		e.Text(loadChunk)
	}
	e.flush()
}

// BenchmarkLoadTool is one tool event through emitter.Tool.
func BenchmarkLoadTool(b *testing.B) {
	_, ems := newLoadServer(b, 1)
	e := ems[0]
	t := ToolEvent{Name: "Bash", Args: []byte(`{"command":"go test ./..."}`), Output: "ok  \tpkg\t0.1s"}
	b.ReportAllocs()
	for b.Loop() {
		e.Tool(t)
	}
}

// BenchmarkLoadStreamMany is the mixed load: many sessions stream text, tools and usage at once from
// GOMAXPROCS goroutines, with an events subscriber (the pump) running. Lock contention shows in
// -mutexprofile/-blockprofile.
func BenchmarkLoadStreamMany(b *testing.B) {
	const sessions = 64
	sv, ems := newLoadServer(b, sessions)
	sv.Hub() // starts the pump that publishes every event to the events topic
	var next atomic.Int64
	tool := ToolEvent{Name: "Read", Args: []byte(`{"path":"a.go"}`), Output: strings.Repeat("x", 200)}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		g := next.Add(1) - 1
		e := ems[g%sessions]
		i := 0
		for pb.Next() {
			i++
			switch i % 10 {
			case 0:
				e.Tool(tool)
			case 1:
				e.Usage(usage.Usage{Input: 1200, Output: 40})
			default:
				e.Text(loadChunk)
			}
		}
		e.flush()
	})
}
