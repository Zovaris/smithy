//go:build harness

package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestConfigFocusedRowShowsTheValueOnce(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.cfg = &fakeSettings{}
	m = cpress(typeIn(m, "/config"), ckey("enter"))
	for _, l := range strings.Split(screen(m), "\n") {
		if strings.Contains(l, "Theme") && strings.Contains(l, "‹") {
			t.Fatalf("the focused row shows option chips and ‹ value ›:\n%s", l)
		}
	}
}

func TestTabBarsKeepAGutterInEveryPalette(t *testing.T) {
	t.Parallel()
	for _, p := range []colorprofile.Profile{colorprofile.ANSI, colorprofile.ANSI256, colorprofile.TrueColor} {
		m := newChatView(nil, "http://127.0.0.1:7477", kit.NewTheme(false, p, false))
		bar := m.tabBar([]string{"Appearance", "Agent", "Models"}, "Appearance", 120)
		if !strings.Contains(ansi.Strip(bar), " Agent   Models ") || strings.Contains(bar, m.chip(" Agent ", m.th.Muted, m.th.Overlay, false)) {
			t.Fatalf("%v: an inactive tab sits on a fill that runs into its neighbours: %q", p, bar)
		}
	}
}
