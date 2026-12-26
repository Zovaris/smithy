package chat

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestChatSpinnerAdvancesAcrossTicks(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.Ascii, true)
	m.width, m.height = 100, 30
	m.current = "s-1"
	m.sessions = []chatSession{{id: "s-1", state: "running", turn: time.Now()}}
	seen := map[string]bool{}
	for range 12 {
		seen[string([]rune(ansi.Strip(m.spinRow(100)))[:30])] = true
		m = chatStep(m, chatFrameMsg{})
	}
	if len(seen) < 3 {
		t.Fatalf("spinner shows %d frames over 12 ticks: %v", len(seen), seen)
	}
}

func TestSpinnerGlyphsSitAtTextHeight(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.Ascii, true)
	for i := range 40 {
		g := m.th.Spinner(i)
		for _, r := range g {
			if r >= 0x2800 && r <= 0x28FF {
				t.Fatalf("frame %d is braille %q", i, g)
			}
		}
		if lipgloss.Width(g) != 1 {
			t.Fatalf("frame %d %q is not one cell", i, g)
		}
	}
}

func TestExitIsQuitAlias(t *testing.T) {
	t.Parallel()
	if !isCommand("exit") {
		t.Fatal("/exit is not a command")
	}
	m := newChatTest(0)
	_, cmd := m.command("/exit")
	if cmd == nil {
		t.Fatal("/exit did not quit")
	}
}

func TestSpinnerIsAnEmberPulseNotASlash(t *testing.T) {
	t.Parallel()
	for _, uni := range []bool{true, false} {
		th := kit.NewTheme(true, colorprofile.Ascii, uni)
		for i := range 40 {
			if g := th.Spinner(i); strings.ContainsAny(g, `|/-\`) {
				t.Fatalf("unicode=%v frame %d is the slash spinner %q", uni, i, g)
			}
		}
	}
}

func TestSpinnerHoldsStillUnderReducedMotion(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.Ascii, true)
	m.still = true
	seen := map[string]bool{}
	for range 12 {
		seen[m.spinner()] = true
		m = chatStep(m, chatFrameMsg{})
	}
	if len(seen) != 1 {
		t.Fatalf("reduced motion shows %d frames: %v", len(seen), seen)
	}
}

func TestSpinRowUsesTheTurnsVerb(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 100, 30
	m.current = "s-1"
	start := time.Unix(5000, 0)
	m.sessions = []chatSession{{id: "s-1", state: "running", turn: start}}
	_, verb := kit.PickTurn("s-1", start)
	for range 5 {
		row := ansi.Strip(m.spinRow(100))
		if !strings.Contains(row, verb) || strings.Contains(row, "working") {
			t.Fatalf("row %q lacks the turn's verb %q", row, verb)
		}
		m = chatStep(m, chatFrameMsg{})
	}
}

func TestSpinRowKeepsTheVerbBeforeARunningTool(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 120, 30
	m.current = "s-1"
	start := time.Unix(7000, 0)
	m.sessions = []chatSession{{id: "s-1", state: "running", turn: start, now: "Read main.go"}}
	_, verb := kit.PickTurn("s-1", start)
	row := ansi.Strip(m.spinRow(120))
	if i, j := strings.Index(row, verb), strings.Index(row, "Read main.go"); i < 0 || j < i {
		t.Fatalf("row %q: want %q then the tool", row, verb)
	}
}

func TestSpinRowNamesTheCallThatRunsNotTheLastThatEnded(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height, m.current = 120, 30, "s-1"
	call := daemon.ToolEvent{ID: "a", Name: "Bash", Args: []byte(`{"command":"go test ./..."}`)}
	m = chatStep(m, sev(1, daemon.KindSessionStatus, "s-1", map[string]string{"status": "working"}))
	m = chatStep(m, sev(2, daemon.KindSessionToolStart, "s-1", call))
	if row := ansi.Strip(m.spinRow(120)); !strings.Contains(row, "Bash go test ./...") {
		t.Fatalf("row %q does not name the running call", row)
	}
	m = chatStep(m, sev(3, daemon.KindSessionTool, "s-1", call))
	if row := ansi.Strip(m.spinRow(120)); strings.Contains(row, "go test") {
		t.Fatalf("row %q names a call that ended", row)
	}
}
