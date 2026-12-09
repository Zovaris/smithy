package chat

import (
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func TestFilesMarkdownRendersAndTogglesToSource(t *testing.T) {
	old := fileMarkdown
	fileMarkdown = func(_ kit.Theme, src string, _ int) (string, bool) {
		return "RENDERED " + strings.ReplaceAll(src, "\n", " | "), true
	}
	defer func() { fileMarkdown = old }()
	m := layoutView(140)
	m.cfg = &fakeFiles{}
	m = cpress(typeIn(m, "/files README.md"), ckey("enter"))
	tb := m.explorer.tabs[m.explorer.tab]
	if !tb.md {
		t.Fatalf("a .md file opens rendered")
	}
	out := screen(m)
	if !strings.Contains(out, "RENDERED # Title") || !strings.Contains(out, "rendered") || !strings.Contains(out, "source") {
		t.Fatalf("rendered view and its toggle:\n%s", out)
	}
	m = cpress(m, ckey("m"))
	if out := screen(m); strings.Contains(out, "RENDERED") || !strings.Contains(out, "## Usage") {
		t.Fatalf("m shows the source:\n%s", out)
	}
	m = cpress(m, ckey("m"))
	if out := screen(m); !strings.Contains(out, "RENDERED") {
		t.Fatalf("m again shows it rendered:\n%s", out)
	}
	m = cpress(typeIn(m, ""), ckey("esc"))
	m = cpress(typeIn(m, "/files main.go"), ckey("enter"))
	if tb := m.explorer.tabs[m.explorer.tab]; tb.md {
		t.Fatalf("a .go file opens as source")
	}
}
