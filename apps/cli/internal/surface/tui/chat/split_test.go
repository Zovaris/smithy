package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

func splitChat(t *testing.T, w int) chatView {
	t.Helper()
	m := newChatTest(0)
	m = chatStep(m, tea.WindowSizeMsg{Width: w, Height: 30})
	busEv(t, &m, daemon.KindSessionStarted, "s-a", api.Session{ID: "s-a", Title: "left work"})
	busEv(t, &m, daemon.KindSessionStarted, "s-b", api.Session{ID: "s-b", Title: "right work"})
	m.into("s-a", chatMsg{who: "you", text: "alpha question"})
	m.into("s-b", chatMsg{who: "you", text: "beta question"})
	m.open("s-a")
	m.overlay = overlayAgents
	m.agentSel = m.listedAt("s-b")
	return cpress(m, tea.KeyPressMsg{Code: '|', Text: "|"})
}

func TestSplitOpensTheSelectedSessionBeside(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 180)
	if m.pair != "s-b" || m.current != "s-a" || m.overlay != overlayNone {
		t.Fatalf("pair %q current %q overlay %v", m.pair, m.current, m.overlay)
	}
	out := screen(m)
	if !strings.Contains(out, "alpha question") || !strings.Contains(out, "beta question") {
		t.Fatalf("both conversations should show:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "alpha question") && strings.Contains(l, "beta question") {
			return
		}
	}
	t.Fatalf("the panes are not side by side:\n%s", out)
}

func TestSplitFocusSwitchKeepsEachComposer(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 180)
	m = typeIn(m, "for a")
	m = cpress(m, tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
	if m.current != "s-b" || m.pair != "s-a" || m.input.Value() != "" {
		t.Fatalf("alt+2: current %q pair %q input %q", m.current, m.pair, m.input.Value())
	}
	m = typeIn(m, "for b")
	m = cpress(m, tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt})
	if m.current != "s-a" || m.input.Value() != "for a" || m.pairIn.Value() != "for b" {
		t.Fatalf("alt+1: current %q input %q other %q", m.current, m.input.Value(), m.pairIn.Value())
	}
	if m.pairLeft() != "s-a" {
		t.Fatalf("left pane is %q", m.pairLeft())
	}
}

func TestSplitClickFocusesThePane(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 180)
	m = cpress(m, tea.MouseClickMsg{Button: tea.MouseLeft, X: 150, Y: 5})
	if m.current != "s-b" {
		t.Fatalf("a click on the right pane should focus it, current %q", m.current)
	}
}

func TestSplitCloseLeavesTheOtherPane(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 180)
	m = cpress(m, tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if m.pair != "" || m.current != "s-b" {
		t.Fatalf("ctrl+x: pair %q current %q", m.pair, m.current)
	}
	if !strings.Contains(screen(m), "beta question") {
		t.Fatal("the other session should fill the screen")
	}
}

func TestSplitNeedsAWideTerminal(t *testing.T) {
	t.Parallel()
	m := splitChat(t, 120)
	if m.pair != "" {
		t.Fatal("a narrow terminal must not split")
	}
	m = splitChat(t, 180)
	m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if out := screen(m); strings.Contains(out, "beta question") || !strings.Contains(out, "alpha question") {
		t.Fatalf("a narrow terminal shows the focused pane only:\n%s", out)
	}
}
