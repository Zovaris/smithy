package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// cellOf is the screen cell where the nth (0-based) s starts on the first row holding it after row from.
func cellOf(t *testing.T, m chatView, s string, from int) (int, int) {
	t.Helper()
	for y, l := range strings.Split(screen(m), "\n") {
		if y < from {
			continue
		}
		if i := strings.Index(l, s); i >= 0 {
			return ansi.StringWidth(l[:i]), y
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, screen(m))
	return 0, 0
}

func clickAt(m chatView, x, y int) chatView {
	return cpress(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestFilesMouseOpensTreeRowsAndTabs(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	f := &fakeFiles{}
	m.cfg = f
	m = cpress(typeIn(m, "/files"), ckey("enter"))
	x, y := cellOf(t, m, "internal", 0)
	m = clickAt(m, x+1, y)
	if len(f.listed) != 2 || f.listed[1] != "internal" || !m.explorer.open["internal"] {
		t.Fatalf("a click on a folder opens it: %v", f.listed)
	}
	x, y = cellOf(t, m, "main.go", 0)
	m = clickAt(m, x+1, y)
	x, y = cellOf(t, m, "x.go", 0)
	m = clickAt(m, x+1, y)
	if fx := m.explorer; len(fx.tabs) != 2 || fx.tabs[fx.tab].path != "internal/x.go" {
		t.Fatalf("clicks on files open them as tabs: %d", len(fx.tabs))
	}
	_, ty := cellOf(t, m, "read-only", 0)
	x, y = cellOf(t, m, "main.go M ×", ty+1)
	m = clickAt(m, x+1, y)
	if fx := m.explorer; fx.tabs[fx.tab].path != "main.go" {
		t.Fatalf("a click on a tab switches to it: %s", fx.tabs[fx.tab].path)
	}
	before := m.explorer.tabs[m.explorer.tab].top
	m = cpress(m, tea.MouseWheelMsg{X: x + 20, Y: y + 5, Button: tea.MouseWheelDown})
	if got := m.explorer.tabs[m.explorer.tab].top; got <= before {
		t.Fatalf("the wheel over the file scrolls it: %d -> %d", before, got)
	}
	x, y = cellOf(t, m, "main.go M ×", ty+1)
	m = clickAt(m, x+len("main.go M "), y)
	if fx := m.explorer; len(fx.tabs) != 1 || fx.tabs[0].path != "internal/x.go" {
		t.Fatalf("a click on × closes the tab: %d", len(fx.tabs))
	}
	if m.overlay != overlayFiles {
		t.Fatalf("clicks keep /files open")
	}
}

func TestFilesMouseTogglesMarkdown(t *testing.T) {
	m := layoutView(140)
	m.cfg = &fakeFiles{}
	m = cpress(typeIn(m, "/files README.md"), ckey("enter"))
	_, ty := cellOf(t, m, "read-only", 0)
	x, y := cellOf(t, m, "source", ty+1)
	m = clickAt(m, x+1, y)
	if tb := m.explorer.tabs[m.explorer.tab]; tb.md {
		t.Fatalf("a click on source shows the source")
	}
	x, y = cellOf(t, m, "rendered", ty+1)
	m = clickAt(m, x+1, y)
	if tb := m.explorer.tabs[m.explorer.tab]; !tb.md {
		t.Fatalf("a click on rendered renders it")
	}
}
