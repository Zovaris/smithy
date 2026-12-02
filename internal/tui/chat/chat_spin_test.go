//go:build harness

package chat

import (
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/internal/tui/kit"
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
		seen[ansi.Strip(m.spinRow(100))[:12]] = true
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
