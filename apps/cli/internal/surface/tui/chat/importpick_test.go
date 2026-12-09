package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type importSessions struct {
	shellSessions
	list []api.ImportableSession
	got  [][4]string
}

func (f *importSessions) ImportableSessions(context.Context, int) ([]api.ImportableSession, error) {
	return f.list, nil
}

func (f *importSessions) ImportSession(_ context.Context, harness, ref, dir, to string) (api.ImportedSession, error) {
	f.got = append(f.got, [4]string{harness, ref, dir, to})
	return api.ImportedSession{Session: "s-new", Harness: harness, Source: ref}, nil
}

func importScene() (chatView, *importSessions) {
	now := time.Now()
	f := &importSessions{list: []api.ImportableSession{
		{Harness: "opencode", ID: "o1", Title: "fix the build", Dir: "/w/api", Updated: now.Add(-3 * time.Hour)},
		{Harness: "claude", ID: "c1", Title: "add login", Dir: "/w/web", Updated: now.Add(-5 * time.Minute)},
		{Harness: "codex", ID: "x1", Title: "refactor store", Dir: "/w/core", Updated: now.Add(-2 * 24 * time.Hour)},
	}}
	m := newChatTest(0)
	m.width, m.height = 120, 36
	m.sess = f
	m.setupSt = &api.Setup{Agents: []agents.Ready{{Name: "claude", Ready: true}, {Name: "codex", Ready: true}, {Name: "gemini"}}}
	return m, f
}

func TestImportListsSessionsByHarnessAndImportsTheSelectedOne(t *testing.T) {
	t.Parallel()
	m, f := importScene()
	m = typeIn(m, "/import")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayImport {
		t.Fatalf("overlay %v:\n%s", m.overlay, out)
	}
	for _, w := range []string{"Claude Code", "Codex", "OpenCode", "add login", "/w/web", "5m ago", "refactor store", "2d ago", "fix the build"} {
		if !strings.Contains(out, w) {
			t.Fatalf("missing %q:\n%s", w, out)
		}
	}
	if strings.Index(out, "Claude Code") > strings.Index(out, "Codex") || strings.Index(out, "Codex") > strings.Index(out, "OpenCode") {
		t.Fatalf("groups out of order:\n%s", out)
	}
	m = cpress(m, ckey("tab"))
	if !strings.Contains(screen(m), "to claude") {
		t.Fatalf("tab picks a target agent:\n%s", screen(m))
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if len(f.got) != 1 || f.got[0] != [4]string{"codex", "x1", "", "claude"} {
		t.Fatalf("imported %v", f.got)
	}
	if m.overlay != overlayNone || m.current != "s-new" {
		t.Fatalf("overlay %v current %q", m.overlay, m.current)
	}
}

func TestImportArgNamesTheTargetAndAnEmptyStoreSaysSo(t *testing.T) {
	t.Parallel()
	m, f := importScene()
	m = typeIn(m, "/import gemini")
	m = cpress(m, ckey("enter"))
	_ = cpress(m, ckey("enter"))
	if len(f.got) != 1 || f.got[0][3] != "gemini" {
		t.Fatalf("imported %v", f.got)
	}
	m, f = importScene()
	f.list = nil
	m = typeIn(m, "/import")
	m = cpress(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "No sessions from Claude Code, Codex or OpenCode") {
		t.Fatalf("empty:\n%s", out)
	}
}
