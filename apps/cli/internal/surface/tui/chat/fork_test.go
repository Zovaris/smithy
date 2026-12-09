package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

type fakeSessFork struct {
	fakeSessModel
	at []string
}

func (f *fakeSessFork) ForkSession(_ context.Context, id string, at int64) (api.Session, error) {
	f.at = append(f.at, fmt.Sprintf("%s@%d", id, at))
	return api.Session{ID: "s-f", Agent: "claude", Title: "fix it", Status: daemon.StatusDone, ForkOf: id, ForkAt: at}, nil
}

func forkChat(t *testing.T) (*fakeSessFork, chatView) {
	t.Helper()
	_, _, m := sessionScene()
	m.width, m.height = 100, 32
	f := &fakeSessFork{}
	m.sess = f
	for i, msg := range []struct{ role, text string }{{"user", "one"}, {"agent", "answer one"}, {"user", "two"}, {"agent", "answer two"}} {
		m.evSeq = int64(10 + 2*i)
		busEv(t, &m, daemon.KindSessionMessage, "s-1", map[string]string{"role": msg.role, "text": msg.text})
	}
	return f, m
}

func TestForkCommandForksTheLastMessageAndOpensTheFork(t *testing.T) {
	t.Parallel()
	f, m := forkChat(t)
	next, cmd := m.command("/fork")
	m = run(next.(chatView), cmd)
	if len(f.at) != 1 || f.at[0] != "s-1@0" {
		t.Fatalf("forked at %v", f.at)
	}
	if m.current != "s-f" || !strings.Contains(screen(m), "forked") {
		t.Fatalf("the fork opens: current %q\n%s", m.current, screen(m))
	}
}

func TestForkPickForksTheChosenMessage(t *testing.T) {
	t.Parallel()
	f, m := forkChat(t)
	next, cmd := m.command("/fork pick")
	m = run(next.(chatView), cmd)
	view := screen(m)
	if !strings.Contains(view, "Fork from") || strings.Index(view, "answer two") > strings.Index(view, "answer one") {
		t.Fatalf("the picker lists the messages, newest first:\n%s", view)
	}
	m = sendKey(sendKey(m, ckey("down")), ckey("enter"))
	if len(f.at) != 1 || f.at[0] != "s-1@14" {
		t.Fatalf("forked at %v", f.at)
	}
	if m.overlay != overlayNone || m.current != "s-f" {
		t.Fatalf("the picker closes on the fork: overlay %v current %q", m.overlay, m.current)
	}
}

func TestForkNeedsASessionWithAMessage(t *testing.T) {
	t.Parallel()
	f, m := forkChat(t)
	m.current = ""
	next, cmd := m.command("/fork")
	m = run(next.(chatView), cmd)
	if len(f.at) != 0 || !strings.Contains(screen(m), "open a session") {
		t.Fatalf("no session: %v\n%s", f.at, screen(m))
	}
	_, _, m = sessionScene()
	m.sess = f
	next, cmd = m.command("/fork pick")
	m = run(next.(chatView), cmd)
	if len(f.at) != 0 || m.overlay != overlayNone || !strings.Contains(screen(m), "no message") {
		t.Fatalf("no message: %v\n%s", f.at, screen(m))
	}
}
