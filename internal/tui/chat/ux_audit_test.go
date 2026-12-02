//go:build harness

package chat

import (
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
