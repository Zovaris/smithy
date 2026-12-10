package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func steppedScene(t *testing.T) (chatView, *[]string) {
	t.Helper()
	m, _ := askScene()
	var got []string
	m.decide = func(id, a string) tea.Cmd { got = append(got, a); return nil }
	qs := []api.Question{{Question: "Which page?", Options: []string{"/a", "/b"}}, {Question: "Flag it?", Options: []string{"yes", "no"}}, {Question: "Copy?", Options: []string{"keep", "rewrite"}}}
	m.setPending([]api.Decision{{ID: "ask:m", Question: qs[0].Question, Options: qs[0].Options, Questions: qs}})
	m.openAsk()
	return m, &got
}

func TestSteppedAskSendsEveryAnswerTogether(t *testing.T) {
	t.Parallel()
	m, got := steppedScene(t)
	if !strings.Contains(screen(m), "1 of 3") || !strings.Contains(screen(m), "Which page?") {
		t.Fatalf("first step:\n%s", screen(m))
	}
	m = chatStep(m, ckey("down"))
	m = chatStep(m, ckey("enter"))
	if len(*got) != 0 || !strings.Contains(screen(m), "Flag it?") || !strings.Contains(screen(m), "2 of 3") {
		t.Fatalf("enter moves to the next question without answering yet: %v\n%s", *got, screen(m))
	}
	m = chatStep(m, ckey("esc"))
	if len(*got) != 0 || !strings.Contains(screen(m), "Copy?") {
		t.Fatalf("esc skips a step: %v\n%s", *got, screen(m))
	}
	chatStep(m, ckey("enter"))
	if len(*got) != 1 || (*got)[0] != "Which page? → /b\nFlag it? → skipped\nCopy? → keep" {
		t.Fatalf("answers %q", *got)
	}
}
