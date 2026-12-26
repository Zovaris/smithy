package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// idleClock hands the test each timer the loop arms, so it decides when idle time has passed.
type idleClock struct{ arms chan chan time.Time }

func (c *idleClock) after(time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	c.arms <- ch
	return ch
}

func (c *idleClock) next(t *testing.T) chan time.Time {
	t.Helper()
	select {
	case ch := <-c.arms:
		return ch
	case <-time.After(5 * time.Second):
		t.Fatal("idle timer never armed")
		return nil
	}
}

func (c *idleClock) none(t *testing.T) {
	t.Helper()
	select {
	case <-c.arms:
		t.Fatal("idle timer armed with nothing new to compact")
	case <-time.After(100 * time.Millisecond):
	}
}

func idleTestSession(t *testing.T, setting string) (*Server, *live, *compactTestRunner, *idleClock, func()) {
	t.Helper()
	sv, _ := compactionTestServer(t)
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	if err := os.WriteFile(cfg, []byte(`{"session":{"idle_compact":"`+setting+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	clock := &idleClock{arms: make(chan chan time.Time, 8)}
	sv.IdleAfter = clock.after
	r := &compactTestRunner{}
	l := &live{s: Session{ID: "s-idle", Agent: "claude"}, runner: r, history: pairedHistory(12, "useful exchange"),
		inbox: make(chan heard, MaxQueued), compactWake: make(chan struct{}, 1), done: make(chan struct{})}
	sv.sessions[l.s.ID] = l
	ctx, cancel := context.WithCancel(context.Background())
	go sv.loop(ctx, l, l.inbox, r, l.done)
	return sv, l, r, clock, func() { cancel(); <-l.done }
}

func compactions(sv *Server, r *compactTestRunner) int {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return len(r.inputs)
}

func waitCompacted(t *testing.T, sv *Server, l *live) {
	t.Helper()
	for range 500 {
		sv.mu.Lock()
		state := l.compaction.State
		sv.mu.Unlock()
		if state == "done" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("idle session never compacted: %+v", l.compaction)
}

func TestIdleCompactionCompactsOnceAfterThreshold(t *testing.T) {
	sv, l, r, clock, stop := idleTestSession(t, "30m")
	defer stop()
	clock.next(t) <- time.Now()
	waitCompacted(t, sv, l)
	clock.none(t)
	if n := compactions(sv, r); n != 1 {
		t.Fatalf("compacted %d times, want once", n)
	}
}

func TestIdleCompactionTimerRestartsOnActivity(t *testing.T) {
	sv, l, r, clock, stop := idleTestSession(t, "15")
	defer stop()
	first := clock.next(t)
	l.inbox <- heard{"one more thing", "local"}
	second := clock.next(t)
	first <- time.Now() // the wait before the message no longer counts
	time.Sleep(50 * time.Millisecond)
	if n := compactions(sv, r); n != 0 {
		t.Fatalf("stale timer compacted after new activity")
	}
	second <- time.Now()
	waitCompacted(t, sv, l)
}

func TestIdleCompactionOffAndBlockers(t *testing.T) {
	sv, _, _, clock, stop := idleTestSession(t, "off")
	defer stop()
	clock.none(t)
	for _, status := range []string{StatusWorking, StatusNeedsYou} {
		l := &live{s: Session{ID: "s-" + status, Status: status}, history: pairedHistory(12, "x")}
		if sv.idleCompactable(l) {
			t.Errorf("session %s is idle-compactable", status)
		}
	}
	done := &live{s: Session{ID: "s-done"}, history: pairedHistory(12, "x"), compaction: compactionRecord{State: "done", Through: 4}}
	if sv.idleCompactable(done) {
		t.Error("a just-compacted session with no new activity is idle-compactable")
	}
}
