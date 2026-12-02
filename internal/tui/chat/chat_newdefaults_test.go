//go:build harness

package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/api"
	"github.com/charmbracelet/x/ansi"
)

func TestUnsentSessionChipsSummariseItsDefaults(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 160, 40
	m.current, m.effort = "", "medium"
	m.setupSt = &api.Setup{Default: api.AgentChoice{Agent: "claude"}}
	got := ansi.Strip(m.metaChips())
	for _, want := range []string{"claude", "default model", "medium effort", "ctrl+l options"} {
		if !strings.Contains(got, want) {
			t.Errorf("new-session chips lack %q: %q", want, got)
		}
	}
}

func TestOpenSessionChipsKeepTheSessionsOwn(t *testing.T) {
	t.Parallel()
	m := headerTest()
	m.sessions = append(m.sessions, chatSession{id: "s-1", agent: "codex", model: "gpt-5"})
	got := ansi.Strip(m.metaChips())
	if !strings.Contains(got, "codex") || strings.Contains(got, "ctrl+l options") || strings.Contains(got, "default model") {
		t.Errorf("open-session chips: %q", got)
	}
}
