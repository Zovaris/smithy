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
