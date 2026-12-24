package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func confirmAsk(lines int) api.Decision {
	q := "Merge this pull request?"
	for i := range lines {
		q += fmt.Sprintf("\nCheck number %d", i+1)
	}
	return api.Decision{ID: "pr:x/0011223344556677", Question: q, Options: []string{"Merge", "Not yet"}}
}

// What a bot asks to confirm is read whole, line by line, and takes only its buttons.
func TestAConfirmationTakesOnlyItsOptions(t *testing.T) {
	t.Parallel()
	m, got := askScene()
	m.pending = []api.Decision{confirmAsk(3)}
	m = chatStep(m, ckey("enter"))
	out := screen(m)
	for _, s := range []string{"Merge this pull request?", "Check number 3", "Not yet"} {
		if !strings.Contains(out, s) {
			t.Fatalf("missing %q:\n%s", s, out)
		}
	}
	if strings.Contains(out, "Type your own answer") {
		t.Fatalf("offers an answer the daemon refuses:\n%s", out)
	}
	m = typeIn(m, "hmm")
	m = chatStep(m, ckey("down"))
	m = chatStep(m, ckey("down"))
	chatStep(m, ckey("enter"))
	if len(*got) != 1 || (*got)[0] != "pr:x/0011223344556677=Not yet" {
		t.Fatalf("decide %v", *got)
	}
}

func TestAQuestionCutByAShortWindowSaysSo(t *testing.T) {
	t.Parallel()
	m, _ := askScene()
	m.pending = []api.Decision{confirmAsk(24)}
	m.height = 24
	m = chatStep(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "more lines: make the window taller") {
		t.Fatalf("hides lines silently:\n%s", out)
	}
}

func TestChillShowsAConfirmationWhole(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.pending = []api.Decision{confirmAsk(3)}
	m.openAsk()
	if out := screen(m); !strings.Contains(out, "Check number 3") || !strings.Contains(out, "2  Not yet") || strings.Contains(out, "Other…") {
		t.Fatalf("over /chill:\n%s", out)
	}
	m.pending = []api.Decision{confirmAsk(24)}
	m.openAsk()
	if out := screen(m); !strings.Contains(out, "more lines: leave /chill to read them") || !strings.Contains(out, "2  Not yet") {
		t.Fatalf("a long one over /chill:\n%s", out)
	}
}
