package chat

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

// digitScene is an empty new session with recent sessions to open and one question waiting.
func digitScene(t *testing.T) (chatView, *[]string, *time.Time) {
	t.Helper()
	m := newChatTest(0)
	m.width, m.height = 120, 40
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	m.sessions = []chatSession{{id: "s-a", state: "done", title: "first", active: now.Add(-time.Minute)}, {id: "s-b", state: "done", title: "second", active: now.Add(-2 * time.Minute)}}
	var got []string
	m.decide = func(id, answer string) tea.Cmd {
		got = append(got, id+"="+answer)
		return nil
	}
	return m, &got, &now
}

func TestDigitsAnswerTheVisibleCardAndSaySo(t *testing.T) {
	t.Parallel()
	m, got, _ := digitScene(t)
	m.setPending([]api.Decision{{ID: "d1", Question: "Ship it?", Options: []string{"yes", "no"}}})
	m.openAsk()
	if out := screen(m); !strings.Contains(out, "1-2 answer") {
		t.Fatalf("the card does not say digits answer it:\n%s", out)
	}
	m = cpress(m, ckey("2"))
	if len(*got) != 1 || (*got)[0] != "d1=no" || m.current == "s-b" {
		t.Fatalf("2 on the visible card: decide %v, current %q", *got, m.current)
	}
}

func TestDigitsOpenRecentWhenNoCardIsVisible(t *testing.T) {
	t.Parallel()
	m, got, _ := digitScene(t)
	m.setPending([]api.Decision{{ID: "d1", Question: "Ship it?", Options: []string{"yes", "no"}}})
	m.openAsk()
	m = cpress(m, ckey("esc"))
	m = cpress(m, ckey("2"))
	if len(*got) != 0 {
		t.Fatalf("a digit answered a dismissed question: %v", *got)
	}
	if m.current != "s-b" {
		t.Fatalf("2 must open the second recent session, current %q", m.current)
	}
}

func TestADigitNeverAnswersACardThatJustPoppedUp(t *testing.T) {
	t.Parallel()
	m, got, now := digitScene(t)
	m = chatStep(m, sev(1, daemon.KindAsked, "", api.Decision{ID: "d1", Question: "Ship it?", Options: []string{"yes", "no"}}))
	if m.overlay != overlayAsk {
		t.Fatal("the arriving question should pop the card")
	}
	m = cpress(m, ckey("2"))
	if len(*got) != 0 || m.current == "s-b" {
		t.Fatalf("a digit typed as the card appeared acted: decide %v, current %q", *got, m.current)
	}
	if m.overlay != overlayAsk {
		t.Fatal("the card must stay up")
	}
	*now = now.Add(time.Second)
	m = cpress(m, ckey("2"))
	if len(*got) != 1 || (*got)[0] != "d1=no" {
		t.Fatalf("once seen, 2 answers: %v", *got)
	}
}
