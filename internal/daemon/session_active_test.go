//go:build harness

package daemon

import (
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/store"
)

func TestSessionActiveFollowsMessagesNotStatus(t *testing.T) {
	t.Parallel()
	sv := &Server{sessions: map[string]*live{}}
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	ev := func(kind, data string, at time.Time) {
		sv.applySession(store.Event{Kind: kind, Session: "s-1", Data: []byte(data), Time: at})
	}
	ev(KindSessionStarted, `{"id":"s-1","dir":"/p"}`, t0)
	if got := sv.sessions["s-1"].s.Active; !got.Equal(t0) {
		t.Fatalf("active after start = %v", got)
	}
	ev(KindSessionMessage, `{"role":"agent","text":"done"}`, t0.Add(time.Hour))
	ev(KindSessionStatus, `{"status":"failed","detail":"the daemon restarted"}`, t0.Add(72*time.Hour))
	s := sv.sessions["s-1"].s
	if !s.Active.Equal(t0.Add(time.Hour)) {
		t.Fatalf("active = %v, want the last message", s.Active)
	}
	if !s.Updated.After(s.Active) {
		t.Fatalf("updated %v should still follow the status", s.Updated)
	}
}
