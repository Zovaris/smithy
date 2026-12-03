//go:build harness

package chat

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func staleChat(t *testing.T) (chatView, *fakeArchive) {
	t.Helper()
	m := newChatTest(0)
	m.width, m.height = 120, 40
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	fake := &fakeArchive{}
	m.sess = fake
	m.sessions = []chatSession{
		{id: "live", state: "running", title: "live work", active: now},
		{id: "fresh", state: "failed", title: "failed today", active: now.Add(-2 * time.Hour)},
		{id: "old1", state: "failed", title: "failed last week", active: now.Add(-7 * 24 * time.Hour)},
		{id: "old2", state: "done", title: "done last week", active: now.Add(-3 * 24 * time.Hour)},
	}
	m.overlay = overlayAgents
	return m, fake
}

func TestAgentsPanelFoldsOldFinishedSessions(t *testing.T) {
	t.Parallel()
	m, _ := staleChat(t)
	box := ansi.Strip(strings.Join(m.agentsBox(make([]string, 40), 120, 40), "\n"))
	if strings.Contains(box, "failed last week") || strings.Contains(box, "done last week") {
		t.Fatalf("old finished sessions are listed:\n%s", box)
	}
	if !strings.Contains(box, "failed today") || !strings.Contains(box, "live work") {
		t.Fatalf("recent sessions are hidden:\n%s", box)
	}
	if !strings.Contains(box, "2 older finished or failed") {
		t.Fatalf("no row for the folded ones:\n%s", box)
	}
	m = cpress(m, tea.KeyPressMsg{Code: 'o', Text: "o"})
	if m.listedAt("old1") < 0 || m.listedAt("old2") < 0 {
		t.Fatal("o does not show the older sessions")
	}
	m = cpress(m, tea.KeyPressMsg{Code: 'o', Text: "o"})
	if m.listedAt("old1") >= 0 {
		t.Fatal("o does not fold them again")
	}
}

func TestAgentsPanelArchivesTheFoldedSessions(t *testing.T) {
	t.Parallel()
	m, fake := staleChat(t)
	m = cpress(m, tea.KeyPressMsg{Code: 'X', Text: "X"})
	if !fake.archived["old1"] || !fake.archived["old2"] || fake.archived["fresh"] || fake.archived["live"] {
		t.Fatalf("X archived %v, want old1 and old2 only", fake.archived)
	}
	box := ansi.Strip(strings.Join(m.agentsBox(make([]string, 40), 120, 40), "\n"))
	if strings.Contains(box, "older finished") {
		t.Fatalf("the fold row stays after archiving:\n%s", box)
	}
}
