package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type fakeSessHandoff struct {
	fakeSessModel
	calls []string
	h     api.Handoff
	err   error
}

func (f *fakeSessHandoff) Handoff(_ context.Context, id, to, path string) (api.Handoff, error) {
	f.calls = append(f.calls, id+"|"+to+"|"+path)
	return f.h, f.err
}

func TestHandoffArgs(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][2]string{
		"":                       {"", ""},
		"to codex":               {"codex", ""},
		"notes/next.md":          {"", "notes/next.md"},
		"to claude:haiku a b.md": {"claude:haiku", "a b.md"},
		"x.md to opencode":       {"opencode", "x.md"},
		"to":                     {"", "to"},
	} {
		if to, path := handoffArgs(in); to != want[0] || path != want[1] {
			t.Errorf("handoffArgs(%q) = %q, %q; want %q", in, to, path, want)
		}
	}
}

func TestHandoffCommandWritesAndMigrates(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	client := &fakeSessHandoff{h: api.Handoff{Session: "s-1", Path: "/w/.smithy/handoffs/2026-12-06-x.md"}}
	m.sess = client
	next, cmd := m.command("/handoff notes/x.md")
	m = run(next.(chatView), cmd)
	if len(client.calls) != 1 || client.calls[0] != "s-1||notes/x.md" {
		t.Fatalf("calls = %v", client.calls)
	}
	if m.current != "s-1" || !strings.Contains(screen(m), "handoff written: /w/.smithy/handoffs/2026-12-06-x.md") {
		t.Fatalf("no path shown: %s", screen(m))
	}
	client.h = api.Handoff{Session: "s-1", Path: "/w/h.md", Agent: "codex", Migrated: "s-9"}
	next, cmd = m.command("/handoff to codex")
	m = run(next.(chatView), cmd)
	if client.calls[1] != "s-1|codex|" || m.current != "s-9" {
		t.Fatalf("migrate: calls %v, open %s", client.calls, m.current)
	}
	client.err = errors.New("the agent returned an empty handoff")
	m.open("s-1")
	next, cmd = m.command("/handoff")
	m = run(next.(chatView), cmd)
	if !strings.Contains(screen(m), "could not write the handoff") {
		t.Fatalf("error not shown: %s", screen(m))
	}
	m.current = ""
	next, cmd = m.command("/handoff")
	m = run(next.(chatView), cmd)
	if len(client.calls) != 3 || !strings.Contains(screen(m), "open a session first") {
		t.Fatalf("without a session: %v %s", client.calls, screen(m))
	}
}
