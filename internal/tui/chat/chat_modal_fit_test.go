//go:build harness

package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestTallModalKeepsTheFooterHintsVisible(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.TrueColor, true)
	m.width, m.height = 100, 20
	want := strings.Split(screen(m), "\n")
	foot := want[len(want)-1]
	if !strings.Contains(foot, "enter send") {
		t.Fatalf("the last row is not the footer: %q", foot)
	}
	box := make([]string, 40)
	for i := range box {
		box[i] = strings.Repeat("x", 30)
	}
	box[len(box)-1] = "box hints"
	screenRows := strings.Split(m.View().Content, "\n")
	out := m.overBox(screenRows, box, 100)
	if len(out) != len(screenRows) {
		t.Fatalf("rows = %d, want %d", len(out), len(screenRows))
	}
	got := stripAll(out)
	if got[len(got)-1] != foot {
		t.Fatalf("the footer is covered:\n%q\nwant %q", got[len(got)-1], foot)
	}
	if !strings.Contains(got[len(got)-2], "box hints") {
		t.Fatalf("a cut box must keep its own hints row, above the footer: %q", got[len(got)-2])
	}
}

func TestUsageFitsAboveTheFooterWithTheSharedHeader(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.TrueColor, true)
	m.width, m.height = 100, 24
	m.cfg = &fakeUsage{}
	m.current = "s1"
	m = cpress(typeIn(m, "/usage"), ckey("enter"))
	rows := strings.Split(screen(m), "\n")
	if len(rows) != m.height || !strings.Contains(rows[len(rows)-1], "enter send") {
		t.Fatalf("usage covers the footer:\n%s", strings.Join(rows, "\n"))
	}
	at := rowOf(t, m, "Usage")
	if !strings.Contains(rows[at-1], "▄▄▄▄") {
		t.Fatalf("usage lacks the accent edge other boxes open with:\n%s", strings.Join(rows, "\n"))
	}
	if !strings.Contains(strings.Join(rows, "\n"), "esc close") {
		t.Fatalf("usage lost its hints row:\n%s", strings.Join(rows, "\n"))
	}
}

func stripAll(l []string) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = ansi.Strip(s)
	}
	return out
}
