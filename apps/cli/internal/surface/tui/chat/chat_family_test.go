package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/charmbracelet/x/ansi"
)

func TestSidebarListsChildSessions(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	busEv(t, &m, daemon.KindSessionStarted, "s-c", api.Session{ID: "s-c", Title: "write the tests", Agent: "codex", Parent: "s1", Status: daemon.StatusWorking})
	rows, urls := m.sideRows()
	at := -1
	for i, r := range rows {
		if strings.Contains(ansi.Strip(r), "write the tests") {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("child missing from the sidebar:\n%s", ansi.Strip(strings.Join(rows, "\n")))
	}
	if r := ansi.Strip(rows[at]); !strings.Contains(r, "└") || !strings.Contains(r, "codex") {
		t.Fatalf("child row lacks tree mark or harness: %q", r)
	}
	if at >= len(urls) || urls[at] != "session:s-c" {
		t.Fatalf("child row does not open the session: %v", urls)
	}
	if !strings.Contains(screen(m), "write the tests") {
		t.Fatalf("child not drawn:\n%s", screen(m))
	}
}
