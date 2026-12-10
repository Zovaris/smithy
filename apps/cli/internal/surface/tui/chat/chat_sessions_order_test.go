package chat

import (
	"testing"
	"time"
)

func TestSessionsListSortsByLastActivityNewestFirst(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	now := time.Date(2026, 12, 9, 18, 46, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	m.dir = "/p/here"
	m.sessions = []chatSession{
		{id: "s-old", state: "done", dir: "/p/here", since: now.Add(-3 * time.Hour), active: now.Add(-2 * time.Hour)},
		{id: "s-busy", state: "done", dir: "/p/here", since: now.Add(-5 * time.Hour), active: now.Add(-time.Minute)},
		{id: "s-kid", state: "done", dir: "/p/here", parent: "s-old", since: now.Add(-90 * time.Minute), active: now.Add(-90 * time.Minute)},
		{id: "s-new", state: "running", dir: "/p/here", since: now.Add(-10 * time.Second)},
	}
	var got []string
	for _, s := range m.listed() {
		got = append(got, s.id)
	}
	want := []string{"s-new", "s-busy", "s-old", "s-kid"}
	if len(got) != len(want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("listed %v, want %v", got, want)
		}
	}
}
