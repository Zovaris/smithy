package chat

import (
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
	"slices"
	"strings"
	"testing"
	"time"
)

func recentIDs(m chatView) []string {
	var ids []string
	for _, s := range m.recent() {
		ids = append(ids, s.id)
	}
	return ids
}

func TestRecentSortsByLastActivity(t *testing.T) {
	t.Parallel()
	now := time.Now()
	m := chatView{dir: "/p", current: "cur", sessions: []chatSession{
		{id: "old-busy", dir: "/p", since: now.Add(-72 * time.Hour), active: now.Add(-time.Minute)},
		{id: "new-idle", dir: "/p", since: now.Add(-time.Hour), active: now.Add(-time.Hour)},
		{id: "no-active", dir: "/p", since: now.Add(-30 * time.Minute)},
		{id: "cur", dir: "/p", since: now, active: now},
		{id: "gone", dir: "/p", since: now, active: now, archived: true},
	}}
	if got, want := recentIDs(m), []string{"old-busy", "no-active", "new-idle"}; !slices.Equal(got, want) {
		t.Fatalf("recent = %v, want %v", got, want)
	}
}

func TestRecentPrefersThisProjectThenFills(t *testing.T) {
	t.Parallel()
	now := time.Now()
	var ss []chatSession
	for i, d := range []string{"/other", "/p", "/other", "/p", "/x", "/x", "/x"} {
		ss = append(ss, chatSession{id: string(rune('a' + i)), dir: d, since: now.Add(-48 * time.Hour), active: now.Add(-time.Duration(i) * time.Minute)})
	}
	m := chatView{dir: "/p", sessions: ss}
	if got, want := recentIDs(m), []string{"b", "d"}; !slices.Equal(got, want) {
		t.Fatalf("recent folds other projects = %v, want %v", got, want)
	}
	m.allProj = true
	if got, want := recentIDs(m), []string{"b", "d", "a", "c", "e"}; !slices.Equal(got, want) {
		t.Fatalf("recent with every project = %v, want %v", got, want)
	}
}

func TestHomeRowShowsActivityAgeAndOtherProject(t *testing.T) {
	t.Parallel()
	now := time.Now()
	m := chatView{dir: "/p"}
	m.th = kit.NewTheme(true, colorprofile.Ascii, true)
	here := strings.Join(m.homeRow(0, chatSession{id: "h", title: "here", dir: "/p", since: now.Add(-72 * time.Hour), active: now.Add(-2 * time.Minute)}, 100, false), "\n")
	if !strings.Contains(here, ago(2*time.Minute)) || strings.Contains(here, ago(72*time.Hour)) {
		t.Fatalf("row age is not the last-activity age: %q", here)
	}
	other := strings.Join(m.homeRow(1, chatSession{id: "o", title: "there", dir: "/q/web", since: now, active: now}, 100, false), "\n")
	if !strings.Contains(other, "web") || strings.Contains(here, "web") {
		t.Fatalf("other project not named in meta: %q / %q", other, here)
	}
}

func TestReplayedEventsSetStartAndActivity(t *testing.T) {
	t.Parallel()
	var m chatView
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	m.event("session_started", "s-1", t0, []byte(`{"id":"s-1","dir":"/p"}`))
	m.event("session_message", "s-1", t0.Add(time.Hour), []byte(`{"role":"agent","text":"done"}`))
	m.event("session_status", "s-1", t0.Add(72*time.Hour), []byte(`{"status":"failed"}`))
	s := m.sessions[0]
	if !s.since.Equal(t0) || !s.lastActive().Equal(t0.Add(time.Hour)) {
		t.Fatalf("since %v active %v", s.since, s.lastActive())
	}
}
