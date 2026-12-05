package chat

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func quitTest(mode string) (chatView, *fakeSessions) {
	m := newChatTest(0)
	f := &fakeSessions{}
	m.width = 120
	m.sess, m.where, m.daemonMode, m.daemonLinger = f, whereBackground, mode, "5m"
	m.sessions = []chatSession{{id: "s-1", state: "running"}, {id: "s-2", state: "waiting"}, {id: "s-3", state: "done"}}
	return m, f
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitAsksOnAttachedWithWork(t *testing.T) {
	t.Parallel()
	m, _ := quitTest("attached")
	n, cmd := m.quit()
	m = n.(chatView)
	if quits(cmd) || !m.quitAsk {
		t.Fatal("quit with work on an attached daemon left without asking")
	}
	if out := screen(m); !strings.Contains(out, "2 sessions are working") || !strings.Contains(out, "[s] stop and quit") {
		t.Fatalf("no prompt:\n%s", out)
	}
	c, _ := m.quitKey(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if c.(chatView).quitAsk || c.(chatView).quitting {
		t.Fatal("c did not cancel")
	}
	k, cmd := m.quitKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !quits(cmd) || k.(chatView).keptWork != 2 {
		t.Fatal("enter (keep going) did not quit")
	}
	if note := k.(chatView).quitNote(); !strings.Contains(note, "until the 2 working sessions finish") {
		t.Fatalf("keep-going note %q", note)
	}
}

func TestQuitStopThenQuit(t *testing.T) {
	t.Parallel()
	m, f := quitTest("attached")
	n, _ := m.quit()
	_, cmd := n.(chatView).quitKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	seq := reflect.ValueOf(cmd())
	if seq.Kind() != reflect.Slice || seq.Len() != 2 {
		t.Fatalf("s should stop then quit, got %T", cmd())
	}
	seq.Index(0).Interface().(tea.Cmd)()
	if !quits(seq.Index(1).Interface().(tea.Cmd)) {
		t.Fatal("s did not quit after stopping")
	}
	if strings.Join(f.stopped, ",") != "s-1,s-2" {
		t.Fatalf("stopped %v, want the working sessions", f.stopped)
	}
}

func TestQuitDoesNotAskOutsideAttached(t *testing.T) {
	t.Parallel()
	for mode, want := range map[string]string{"linger": "keeps running (2 working)", "persistent": "(2 working); smithy stop ends it"} {
		m, _ := quitTest(mode)
		n, cmd := m.quit()
		if !quits(cmd) {
			t.Fatalf("%s: quit asked", mode)
		}
		if note := n.(chatView).quitNote(); !strings.Contains(note, want) {
			t.Errorf("%s: note %q lacks %q", mode, note, want)
		}
	}
	m, _ := quitTest("attached")
	m.sessions = nil
	n, cmd := m.quit()
	if !quits(cmd) || !strings.Contains(n.(chatView).quitNote(), "exits with this window") {
		t.Fatal("attached with no work should quit and say the daemon exits")
	}
	m, _ = quitTest("linger")
	m.sessions = nil
	n, _ = m.quit()
	if note := n.(chatView).quitNote(); !strings.Contains(note, "exits in 5m unless you reconnect") {
		t.Fatalf("linger note %q", note)
	}
}
