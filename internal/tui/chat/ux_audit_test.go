//go:build harness

package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/internal/api"
)

func TestNewSessionWhileScrolledUpDoesNotPanic(t *testing.T) {
	t.Parallel()
	m := newChatTest(60)
	_ = screen(m)
	m = chatStep(m, ckey("pgup"))
	_ = screen(m)
	if m.offset == 0 {
		t.Fatal("pgup did not scroll")
	}
	m = typeIn(m, "/new")
	m = chatStep(m, ckey("enter"))
	_ = screen(m)
}

func TestDecisionsOpensTheQuestionWaiting(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 120, 40
	m.pending = []api.Decision{{ID: "d-1", Question: "Commit the change?", Options: []string{"commit", "not yet"}}}
	m = typeIn(m, "/decisions")
	m = chatStep(m, ckey("enter"))
	if m.overlay != overlayAsk || !strings.Contains(screen(m), "Commit the change?") {
		t.Fatalf("/decisions:\n%s", screen(m))
	}
}

func TestFooterHelpHintNamesTheWholeKey(t *testing.T) {
	t.Parallel()
	m := framedChat("steel", 160)
	m.height = 40
	if out := screen(m); !strings.Contains(out, "? enter help") {
		t.Fatalf("the footer must say ? then enter opens help:\n%s", out)
	}
}

func TestSlashPopupShowsWholeDescriptionsWhenWide(t *testing.T) {
	t.Parallel()
	m := framedChat("steel", 100)
	m.height = 40
	items := []popupItem{{label: "/new", desc: "start a new session; your next message opens it"}}
	for range popupMax + 4 {
		items = append(items, popupItem{label: "/x", desc: "x"})
	}
	items = append(items, popupItem{label: "/a-very-long-skill-name-that-is-off-screen", skill: true})
	first := ansi.Strip(m.popupRows(items, popupWidth(m.width-2*m.pad()))[0])
	if !strings.Contains(first, "start a new session; your next message opens it") {
		t.Fatalf("popup cuts descriptions at 100 columns: %q", first)
	}
}

func TestPaletteKeepsWaitingShortAndGoToNearTheTop(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	for i := range 12 {
		m.pending = append(m.pending, api.Decision{ID: fmt.Sprintf("d-%d", i), Question: fmt.Sprintf("question %d", i)})
	}
	m.sessions = append(m.sessions, chatSession{id: "s-1", title: "a session"})
	items := m.palItems()
	waiting, goTo, sessions := 0, -1, -1
	for i, it := range items {
		switch it.group {
		case "WAITING ON YOU":
			waiting++
		case "GO TO":
			if goTo < 0 {
				goTo = i
			}
		case "SESSIONS":
			if sessions < 0 {
				sessions = i
			}
		}
	}
	if waiting > 4 {
		t.Fatalf("%d waiting rows: the rest belong behind /decisions", waiting)
	}
	if goTo < 0 || sessions < 0 || goTo > sessions {
		t.Fatalf("Go to at %d, sessions at %d", goTo, sessions)
	}
	m.pal = palette{query: "question 7"}
	it := m.palItems()
	if len(it) != 1 {
		t.Fatalf("a query still finds every waiting item: %d", len(it))
	}
	it[0].run(&m)
	if m.overlay != overlayAsk || m.pending[0].Question != "question 7" {
		t.Fatalf("picking a waiting item opens it: overlay %d first %q", m.overlay, m.pending[0].Question)
	}
}

func TestModalsUseTheRoomOfAWideTerminal(t *testing.T) {
	t.Parallel()
	m := framedChat("steel", 220)
	m.height = 50
	m = typeIn(m, "/help")
	m = chatStep(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "ctrl+x closes the focused one") {
		t.Fatalf("a 220-column terminal still cuts the empty state:\n%s", out)
	}
	if bw, _ := framedChat("steel", 100).boxSize(100, 32); bw != 88 {
		t.Fatalf("100 columns keep the 88-column box: %d", bw)
	}
}

func TestPaneTitleKeepsTheStateOfALongTitle(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.sessions = []chatSession{{id: "s-1", title: strings.Repeat("a long session title ", 6), state: "failed"}}
	row := ansi.Strip(m.paneTitle("s-1", "ctrl+]", true, 60))
	if !strings.Contains(row, "…") || !strings.Contains(row, "failed") || ansi.StringWidth(row) != 60 {
		t.Fatalf("pane title %q (%d cells)", row, ansi.StringWidth(row))
	}
}

func TestRepeatedNotesCollapseIntoOneRow(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 100, 30
	for range 5 {
		m.push(chatMsg{who: "daemon", kind: "note", text: "PR #42 checks green"})
	}
	m.push(chatMsg{who: "agent", text: "done"})
	m.push(chatMsg{who: "agent", text: "done"})
	out := screen(m)
	if strings.Count(out, "PR #42 checks green") != 1 || !strings.Contains(out, "×5") || strings.Count(out, "done") != 2 {
		t.Fatalf("repeated notes:\n%s", out)
	}
}

func TestSettingsLabelsUseTheRoomTheyHave(t *testing.T) {
	t.Parallel()
	if n := configNameW(110, false); n < 40 {
		t.Fatalf("a 110-column settings box cuts labels at %d cells", n)
	}
	if n := configNameW(60, false); n != 24 {
		t.Fatalf("a narrow box keeps 24 cells for the label: %d", n)
	}
}
