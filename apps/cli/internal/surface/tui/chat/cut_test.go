package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

type fakeSessCut struct {
	fakeSessModel
	ids []string
}

func (f *fakeSessCut) CutSession(_ context.Context, id string) (api.Session, error) {
	f.ids = append(f.ids, id)
	return api.Session{ID: "s-c", Agent: "claude", Title: "fix it", Status: daemon.StatusDone, CutFrom: id}, nil
}

func TestCutCommandCutsTheOpenSessionAndOpensTheNewOne(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	m.width, m.height = 100, 32
	f := &fakeSessCut{}
	m.sess = f
	next, cmd := m.command("/cut")
	m = run(next.(chatView), cmd)
	if len(f.ids) != 1 || f.ids[0] != "s-1" || m.current != "s-c" {
		t.Fatalf("cut %v, current %q", f.ids, m.current)
	}
}

func TestCutNeedsASessionAndNoArgument(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	f := &fakeSessCut{}
	m.sess = f
	next, cmd := m.command("/cut now")
	m = run(next.(chatView), cmd)
	if len(f.ids) != 0 || !strings.Contains(screen(m), "usage: /cut") {
		t.Fatalf("argument: %v\n%s", f.ids, screen(m))
	}
	m.current = ""
	next, cmd = m.command("/cut")
	m = run(next.(chatView), cmd)
	if len(f.ids) != 0 || !strings.Contains(screen(m), "open a session") {
		t.Fatalf("no session: %v\n%s", f.ids, screen(m))
	}
}

func TestCutEventTellsTheOldSessionWhereItWent(t *testing.T) {
	t.Parallel()
	_, _, m := sessionScene()
	m.width, m.height = 100, 32
	busEv(t, &m, daemon.KindSessionCut, "s-1", map[string]string{"to": "s-9"})
	if !strings.Contains(screen(m), "continues in s-9") {
		t.Fatalf("no cut line:\n%s", screen(m))
	}
}
