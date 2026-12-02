//go:build harness

package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/daemon"
)

type fakeSessCompact struct {
	fakeSessModel
	ids []string
}

func TestCompactionEventShowsStatusWithoutSummary(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	m.sessionEvent(daemon.KindSessionCompaction, "s-1", []byte(`{"state":"done","summary":"private continuation context"}`))
	view := screen(m)
	if !strings.Contains(view, "context compacted") || strings.Contains(view, "private continuation context") {
		t.Fatalf("expected only the compaction status: %s", view)
	}
}

func (f *fakeSessCompact) CompactSession(_ context.Context, id string) error {
	f.ids = append(f.ids, id)
	return nil
}

func TestCompactCommandTargetsOpenSession(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	client := &fakeSessCompact{}
	m.sess = client
	next, cmd := m.command("/compact")
	m = run(next.(chatView), cmd)
	if len(client.ids) != 1 || client.ids[0] != "s-1" {
		t.Fatalf("compaction requested for %v", client.ids)
	}
	m.current = ""
	next, cmd = m.command("/compact")
	m = run(next.(chatView), cmd)
	if len(client.ids) != 1 || !strings.Contains(screen(m), "open a session") {
		t.Fatalf("expected guidance without a session: %s", screen(m))
	}
}

func TestSessionNoticeShowsAsSystemLine(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	m.sessionEvent(daemon.KindSessionNotice, "s-1", []byte(`{"text":"warning: --mode auto is not available for this account; continuing in the default mode."}`))
	if view := screen(m); !strings.Contains(view, "--mode auto is not available") {
		t.Fatalf("notice missing: %s", view)
	}
}

func TestRoleFallbackMovesTheSessionAndToasts(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	note := "claude usage limit → using codex:gpt-5 (role main)"
	m.sessionEvent(daemon.KindSessionNotice, "s-1", []byte(`{"text":"`+note+`","fallback":"true"}`))
	m.sessionEvent(daemon.KindSessionModel, "s-1", []byte(`{"model":"gpt-5","agent":"codex"}`))
	s := m.sessionByID("s-1")
	if s == nil || s.agent != "codex" || s.model != "gpt-5" {
		t.Fatalf("session = %+v", s)
	}
	var toasted bool
	for _, n := range m.noise {
		toasted = toasted || n.text == note
	}
	if !toasted || !strings.Contains(screen(m), "using codex:gpt-5") {
		t.Fatalf("fallback not shown: toasted=%v %s", toasted, screen(m))
	}
}
