//go:build harness

package chat

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/internal/api"
)

type runSessions struct {
	fakeSessions
	ran [][2]string
}

func (f *runSessions) RunSuggestion(_ context.Context, id, cmd string) (api.TaskRunView, error) {
	f.ran = append(f.ran, [2]string{id, cmd})
	return api.TaskRunView{ID: "j1"}, nil
}

func suggestChat(t *testing.T) (chatView, *runSessions) {
	t.Helper()
	f := &runSessions{}
	m := newChatTest(0)
	m.height = 30
	m.sess = f
	m.current = "s1"
	m.sessions = []chatSession{{id: "s1", dir: "/work/proj"}}
	m.push(chatMsg{who: "agent", text: "Run the tests:\n```bash run\ngo test ./...\n```\nthen tell me."})
	return m, f
}

func TestRunBlockNeverRunsOnItsOwn(t *testing.T) {
	t.Parallel()
	m, f := suggestChat(t)
	if len(f.ran) != 0 {
		t.Fatal("a suggestion runs only on a key")
	}
	if s := screen(m); !strings.Contains(s, "go test ./...") || !strings.Contains(s, "to run the suggested") {
		t.Fatalf("the block shows with a hint:\n%s", s)
	}
	m = cpress(m, ckey("up"))
	if s := screen(m); !strings.Contains(s, "enter run") || !strings.Contains(s, "e edit") {
		t.Fatalf("up focuses the suggestion:\n%s", s)
	}
	m = cpress(m, ckey("enter"))
	if len(f.ran) != 1 || f.ran[0] != [2]string{"s1", "go test ./..."} {
		t.Fatalf("enter runs it in the session: %v", f.ran)
	}
	if strings.Contains(screen(m), "enter run") {
		t.Fatal("a run suggestion is done")
	}
}

func TestRunBlockEditAndDismiss(t *testing.T) {
	t.Parallel()
	m, f := suggestChat(t)
	m = cpress(m, ckey("up"))
	m = cpress(m, ckey("e"))
	if m.input.Value() != "go test ./..." {
		t.Fatalf("e puts the command in the composer: %q", m.input.Value())
	}
	m = typeIn(m, " -run X")
	m = cpress(m, ckey("enter"))
	if len(f.ran) != 1 || f.ran[0][1] != "go test ./... -run X" {
		t.Fatalf("enter runs the edited command, not a message: %v", f.ran)
	}
	m, f = suggestChat(t)
	m = cpress(m, ckey("up"))
	m = cpress(m, ckey("x"))
	if len(f.ran) != 0 || strings.Contains(screen(m), "to run") {
		t.Fatalf("x dismisses: %v\n%s", f.ran, screen(m))
	}
}

func TestRunBlockInEachSplitPane(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 180)
	f := &runSessions{}
	m.sess = f
	m.into("s-a", chatMsg{who: "agent", text: "```bash run\nmake a\n```"})
	m.into("s-b", chatMsg{who: "agent", text: "```bash run\nmake b\n```"})
	m = cpress(m, ckey("up"))
	m = cpress(m, ckey("e"))
	m = cpress(m, tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
	m = cpress(m, ckey("up"))
	m = cpress(m, ckey("enter"))
	if len(f.ran) != 1 || f.ran[0] != [2]string{"s-b", "make b"} {
		t.Fatalf("the right pane runs its own block: %v", f.ran)
	}
	m = cpress(m, tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt})
	if m.input.Value() != "make a" {
		t.Fatalf("the left pane keeps its edit: %q", m.input.Value())
	}
	m = cpress(m, ckey("enter"))
	if len(f.ran) != 2 || f.ran[1] != [2]string{"s-a", "make a"} {
		t.Fatalf("enter in the left pane runs its edited command: %v", f.ran)
	}
}
