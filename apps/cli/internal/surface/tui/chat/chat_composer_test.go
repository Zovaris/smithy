package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func TestComposerCommandIsAPill(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.th = kit.NewTheme(true, colorprofile.TrueColor, false)
	m = typeIn(m, "/btw ")
	l, ok := m.commandLine()
	if !ok {
		t.Fatal("no command line")
	}
	i := strings.Index(l, "/btw")
	if i < 0 || !strings.Contains(l[:i], "48;2;") {
		t.Fatalf("command has no background pill: %q", l)
	}
}

func TestComposerChipsAKnownSkill(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.setupSt = &api.Setup{Skills: []string{"use-smithy"}, Paths: map[string]string{"use-smithy": "/x/use-smithy/SKILL.md"}}
	m = typeIn(m, "/use-smithy ")
	if s := screen(m); !strings.Contains(s, "/use-smithy "+skillHint) {
		t.Fatalf("no skill chip hint:\n%s", s)
	}
	if s := screen(typeIn(newChatTest(0), "/nope ")); strings.Contains(s, skillHint) {
		t.Fatalf("unknown name chipped:\n%s", s)
	}
}

func TestComposerShowsTheArgumentHintAfterACommand(t *testing.T) {
	t.Parallel()
	m := typeIn(newChatTest(0), "/btw ")
	if s := screen(m); !strings.Contains(s, "/btw ask a side question…") {
		t.Fatalf("no hint after /btw:\n%s", s)
	}
	m = typeIn(m, "why")
	if s := screen(m); strings.Contains(s, "ask a side question") || !strings.Contains(s, "/btw why") {
		t.Fatalf("hint stays once the argument is typed:\n%s", s)
	}
	if s := screen(typeIn(newChatTest(0), "/stop ")); strings.Contains(s, "…") {
		t.Fatalf("hint on a command with no argument:\n%s", s)
	}
}

func TestComposerEnterWaitsForARequiredArgument(t *testing.T) {
	t.Parallel()
	m := typeIn(newChatTest(0), "/btw ")
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.input.Value(); got != "/btw " {
		t.Fatalf("enter cleared the command: %q", got)
	}
	if s := screen(m); strings.Contains(s, "usage:") || !strings.Contains(s, "ask a side question…") {
		t.Fatalf("enter sent the bare command:\n%s", s)
	}
	if !m.argNudge {
		t.Fatal("enter does not mark the missing argument")
	}
	if m = typeIn(m, "x"); m.argNudge {
		t.Fatal("typing keeps the mark")
	}
}

func TestArgHintsNameKnownCommands(t *testing.T) {
	t.Parallel()
	for k := range argHints {
		if !isCommand(k) {
			t.Errorf("argHints names %q, not a command", k)
		}
	}
}

func TestComposerDefaultsToOneRow(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	if h := m.input.Height(); h != 1 {
		t.Fatalf("empty composer height %d, want 1", h)
	}
}

func TestComposerNewlineKeysBreakTheLine(t *testing.T) {
	t.Parallel()
	for _, k := range []tea.KeyPressMsg{
		{Code: tea.KeyEnter, Mod: tea.ModShift},
		{Code: tea.KeyEnter, Mod: tea.ModAlt},
		{Code: 'j', Mod: tea.ModCtrl},
	} {
		m := newChatTest(0)
		m = typeIn(m, "a")
		m = chatStep(m, k)
		m = typeIn(m, "b")
		if got := m.input.Value(); got != "a\nb" {
			t.Fatalf("%s: got %q", k.String(), got)
		}
	}
}

func TestComposerPasteKeepsNewlines(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m = chatStep(m, tea.PasteMsg{Content: "one\ntwo\nthree"})
	if got := m.input.Value(); got != "one\ntwo\nthree" {
		t.Fatalf("got %q", got)
	}
}

func TestComposerGrowsToTenThenScrollsAndShrinksAfterSend(t *testing.T) {
	t.Parallel()
	f := &fakeSessions{}
	m := newChatTest(0)
	m.sess = f
	m = chatStep(m, tea.PasteMsg{Content: strings.Repeat("line\n", 5) + "end"})
	if h := m.input.Height(); h != 6 {
		t.Fatalf("6 lines: height %d", h)
	}
	m = chatStep(m, tea.PasteMsg{Content: strings.Repeat("\nmore", 14)})
	if h := m.input.Height(); h != 10 {
		t.Fatalf("20 lines: height %d, want 10", h)
	}
	if n := strings.Count(m.input.Value(), "\n"); n != 19 {
		t.Fatalf("content clipped: %d newlines", n)
	}
	m = cpress(m, ckey("enter"))
	if m.input.Value() != "" || m.input.Height() != 1 {
		t.Fatalf("after send: %q height %d", m.input.Value(), m.input.Height())
	}
	if len(f.started) != 1 || !strings.Contains(f.started[0], "line\nline") {
		t.Fatalf("sent %q", f.started)
	}
}

func TestFooterShowsNewlineHint(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	if !strings.Contains(screen(m), "shift+enter newline") {
		t.Fatalf("no newline hint:\n%s", screen(m))
	}
}
