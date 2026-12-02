//go:build harness

package chat

import (
	"strings"
	"testing"
)

func TestNavMatchesTheWeb(t *testing.T) {
	t.Parallel()
	var got []string
	for _, g := range navGroups {
		var l []string
		for _, i := range g.items {
			l = append(l, i.label)
		}
		got = append(got, g.label+": "+strings.Join(l, ", "))
	}
	want := []string{"Work: Sessions, Decisions, Board", "Watch: Usage, Bench", "Automate: Automations, Memory", "Configure: Settings"}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Fatalf("nav = %q, want %q", got, want)
	}
}

func TestPaletteGoesTo(t *testing.T) {
	t.Parallel()
	m := chatStep(newChatScene(), ckey("ctrl+k"))
	m = typeIn(m, "go to usage")
	if l := m.palItems(); len(l) != 1 || l[0].label != "Usage" || l[0].key != "/usage" {
		t.Fatalf("go to usage: %+v", l)
	}
	m = chatStep(newChatScene(), ckey("ctrl+k"))
	m = typeIn(m, "go to automations")
	if l := m.palItems(); len(l) != 1 || l[0].key != "/automations" {
		t.Fatalf("go to automations: %+v", l)
	}
}

func TestAutomationsOpensWorkflows(t *testing.T) {
	t.Parallel()
	a, _ := newChatScene().command("/automations")
	w, _ := newChatScene().command("/" + automationsCmd)
	if screen(a.(chatView)) != screen(w.(chatView)) {
		t.Fatal("/automations does not open what /" + automationsCmd + " opens")
	}
}
