package chat

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/charmbracelet/x/ansi"
)

type fakeArchive struct {
	fakeSessions
	archived map[string]bool
}

func (f *fakeArchive) SetSessionArchived(_ context.Context, id string, on bool) (api.Session, error) {
	if f.archived == nil {
		f.archived = map[string]bool{}
	}
	f.archived[id] = on
	return api.Session{ID: id, Title: id, Archived: on}, nil
}

func TestAgentsPanelArchivesSessions(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 120, 32
	fake := &fakeArchive{}
	m.sess = fake
	busEv(t, &m, daemon.KindSessionStarted, "s-a", api.Session{ID: "s-a", Title: "keep me"})
	busEv(t, &m, daemon.KindSessionStarted, "s-b", api.Session{ID: "s-b", Title: "old work"})
	m.overlay = overlayAgents
	m.agentSel = m.listedAt("s-b")
	m = cpress(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !fake.archived["s-b"] {
		t.Fatalf("x did not archive: %v", fake.archived)
	}
	if m.listedAt("s-b") >= 0 {
		t.Fatal("an archived session is still listed")
	}
	box := ansi.Strip(strings.Join(m.agentsBox(make([]string, 32), 120, 32), "\n"))
	if strings.Contains(box, "old work") || !strings.Contains(box, "archived") {
		t.Fatalf("panel shows the archived session or lacks the toggle:\n%s", box)
	}
	m = cpress(m, tea.KeyPressMsg{Code: 'v', Text: "v"})
	if m.listedAt("s-b") < 0 || m.listedAt("s-a") >= 0 {
		t.Fatal("v does not switch to the archived list")
	}
	m.agentSel = m.listedAt("s-b")
	m = cpress(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if fake.archived["s-b"] {
		t.Fatal("x in the archived list did not unarchive")
	}
	busEv(t, &m, daemon.KindSessionArchive, "s-a", map[string]bool{"archived": true})
	m.showArchived = false
	if m.listedAt("s-a") >= 0 {
		t.Fatal("an archive event from another client is ignored")
	}
}
