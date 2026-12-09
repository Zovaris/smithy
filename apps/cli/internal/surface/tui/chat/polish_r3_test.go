package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func TestSlashPopupHasNoAccentBarOnTop(t *testing.T) {
	t.Parallel()
	m := framedChat("steel", 100)
	items := m.slashPopup("")
	for _, r := range m.popupRows(items, 60) {
		if strings.Contains(ansi.Strip(r), "▄") {
			t.Fatalf("no thick accent bar above the popup: %q", ansi.Strip(r))
		}
	}
}

func TestSlashPopupWrapsAround(t *testing.T) {
	t.Parallel()
	m := typeIn(framedChat("steel", 100), "/")
	n := len(m.popup())
	if n < 3 {
		t.Fatalf("popup rows: %d", n)
	}
	m = sendKey(m, ckey("up"))
	if m.popSel != n-1 {
		t.Fatalf("up on the first row goes to the last: %d of %d", m.popSel, n)
	}
	m = sendKey(m, ckey("down"))
	if m.popSel != 0 {
		t.Fatalf("down on the last row goes to the first: %d", m.popSel)
	}
}

func configChat(rows ...api.SettingRow) chatView {
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.cfg = &fakeSettings{}
	m.overlay, m.pal = overlayConfig, palette{}
	m.palSet = rows
	return m
}

func TestEveryListWrapsAround(t *testing.T) {
	t.Parallel()
	m := configChat()
	n := len(m.configRows())
	m = sendKey(m, ckey("up"))
	if m.pal.sel != n-1 {
		t.Fatalf("settings: up on the first row goes to the last: %d of %d", m.pal.sel, n)
	}
	m = sendKey(m, ckey("down"))
	if m.pal.sel != 0 {
		t.Fatalf("settings: down on the last goes to the first: %d", m.pal.sel)
	}
	p := newChatTest(0)
	p.overlay = overlayPalette
	if k := len(p.palItems()); k > 1 {
		p = sendKey(p, ckey("up"))
		if p.pal.sel != k-1 {
			t.Fatalf("palette: up on the first row goes to the last: %d of %d", p.pal.sel, k)
		}
	}
}

func TestModalsOpenAndCloseWithoutMotion(t *testing.T) {
	t.Parallel()
	m := framedChat("steel", 100)
	m.still = false
	m = sendKey(typeIn(m, "/theme"), ckey("enter"))
	if m.animating() {
		t.Fatal("a modal opens at rest: no entrance frames")
	}
	at := screen(m)
	m = chatStep(m, chatFrameMsg{})
	if screen(m) != at {
		t.Fatal("the modal does not move after it opens")
	}
	m = sendKey(m, ckey("esc"))
	if m.animating() {
		t.Fatal("a modal closes at once")
	}
}

func TestDemoCommandsAreGone(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"ask", "answer", "welcome", "prompt"} {
		if isCommand(c) {
			t.Errorf("/%s is a demo or adds nothing; it is not a command", c)
		}
		n, _ := newChatScene().command("/" + c)
		m := n.(chatView)
		if m.overlay != overlayNone || !strings.Contains(screen(m), "unknown command /"+c) {
			t.Errorf("/%s still does something:\n%s", c, screen(m))
		}
	}
}

func TestSidebarEndsWithTheInputBand(t *testing.T) {
	t.Parallel()
	m := gridScene(140)
	m.th = kit.NamedTheme("steel", true, colorprofile.TrueColor, true)
	m.where = whereBackground
	if !m.sideOn() {
		t.Fatal("scene shows no sidebar")
	}
	raw := strings.Split(m.View().Content, "\n")
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	foot := len(lines) - 1
	raised, _, _ := strings.Cut(on(m.th.Raised).Render("x"), "x")
	if strings.Contains(raw[foot-1], raised) {
		t.Fatalf("the row under the input band carries no sidebar: %q", raw[foot-1])
	}
	if !strings.Contains(raw[foot-2], raised) {
		t.Fatal("the sidebar reaches the input band's last row")
	}
	if !strings.Contains(lines[foot-2], "smithy stop ends it") {
		t.Fatalf("the sidebar's last row sits beside the input band's last row:\n%s", strings.Join(lines[foot-4:], "\n"))
	}
}

// chipAt is the middle of the last s on screen.
func chipAt(t *testing.T, m chatView, s string) (int, int) {
	t.Helper()
	lines := strings.Split(screen(m), "\n")
	for y := len(lines) - 1; y >= 0; y-- {
		if i := strings.LastIndex(lines[y], s); i >= 0 {
			return ansi.StringWidth(lines[y][:i]) + ansi.StringWidth(s)/2, y
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, screen(m))
	return 0, 0
}

func clickOn(t *testing.T, m chatView, s string) (chatView, tea.Cmd) {
	t.Helper()
	x, y := chipAt(t, m, s)
	n, cmd := m.click(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return n.(chatView), cmd
}

func TestChipsThatLookLikeButtonsAct(t *testing.T) {
	t.Parallel()
	m := newChatScene()
	m.width, m.height = 140, 40
	if n, _ := clickOn(t, m, "ctrl+k palette"); n.overlay != overlayPalette {
		t.Fatalf("the palette chip opens the palette: %v", n.overlay)
	}
	if n, _ := clickOn(t, m, " "+m.mode.String()+" "); n.mode == m.mode {
		t.Fatal("the mode chip moves the transcript mode on")
	}
	idle := m
	idle.sessions, idle.pending = nil, nil
	if n, _ := clickOn(t, idle, " idle "); n.overlay != overlayAgents {
		t.Fatalf("the idle chip opens the agents panel: %v", n.overlay)
	}
	tend := m
	tend.tendMode, tend.cfg = "fix", &fakeSettings{}
	if _, cmd := clickOn(t, tend, "tend fix"); cmd == nil {
		t.Fatal("the tend chip runs /tend")
	}
	m.setupSt = &api.Setup{Default: api.AgentChoice{Agent: "claude", Model: "sonnet"}}
	if n, _ := clickOn(t, m, " claude "); n.overlay != overlayPicker {
		t.Fatalf("the composer's agent chip opens the agent picker: %v", n.overlay)
	}
	if n, _ := clickOn(t, m, " sonnet "); n.overlay != overlayPicker || n.setupStep != stepModel {
		t.Fatalf("the composer's model chip opens the model list: %v", n.overlay)
	}
}
