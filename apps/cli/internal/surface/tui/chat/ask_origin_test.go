package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func askElsewhere() chatView {
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.sessions = []chatSession{
		{id: "s-1a2b3c4d5e6f", title: "fix the login", dir: "/tmp/acme/web", state: "working"},
		{id: "s-99887766", title: "other work", dir: "/tmp/acme/api"},
	}
	m.current = "s-99887766"
	m.pending = []api.Decision{{ID: "d-7", Question: "Ship it?", Options: []string{"yes", "no"}, Session: "s-1a2b3c4d5e6f"}}
	m.openAsk()
	return m
}

// rc5: an ask shown outside its own session's chat names that session: title, project and short id.
func TestAskFromAnotherSessionNamesIt(t *testing.T) {
	t.Parallel()
	out := screen(askElsewhere())
	for _, want := range []string{"fix the login", "web", "1a2b3c4d", "ctrl+g"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the ask lacks %q:\n%s", want, out)
		}
	}
	m := askElsewhere()
	m.current = "s-1a2b3c4d5e6f"
	if strings.Contains(screen(m), "ctrl+g") {
		t.Fatal("in its own session the ask needs no jump")
	}
}

func TestAskJumpOpensItsSessionAndAnswersThere(t *testing.T) {
	t.Parallel()
	m := askElsewhere()
	var got [2]string
	m.decide = func(id, a string) tea.Cmd { got = [2]string{id, a}; return nil }
	m = chatStep(m, tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	if m.current != "s-1a2b3c4d5e6f" || m.overlay != overlayAsk {
		t.Fatalf("ctrl+g: current %q overlay %v", m.current, m.overlay)
	}
	m = chatStep(m, ckey("enter"))
	if got != [2]string{"d-7", "yes"} {
		t.Fatalf("answer went to %v", got)
	}
}
