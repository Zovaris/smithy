package chat

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func planAsk(tasks int) api.Decision {
	q := "Plan for: dark mode in the shop"
	for i := range tasks {
		q += fmt.Sprintf("\n%d. Task number %d\n   What it does and how to check it", i+1, i+1)
	}
	q += "\nCreate these issues in Linear team TK? Nothing starts by itself: to have smithy auto build one, add the label auto."
	return api.Decision{ID: "intake:idea-0011223344556677", Question: q, Options: []string{"yes", "no"}}
}

// The plan of a chat idea is read whole, line by line, and takes only its yes or no.
func TestAnIdeasPlanIsReadableAndTakesYesOrNo(t *testing.T) {
	t.Parallel()
	m, got := askScene()
	m.pending = []api.Decision{planAsk(3)}
	m = chatStep(m, ckey("enter"))
	out := screen(m)
	for _, s := range []string{"1. Task number 1", "3. Task number 3", "Create these issues in Linear team TK?", "yes", "no"} {
		if !strings.Contains(out, s) {
			t.Fatalf("missing %q:\n%s", s, out)
		}
	}
	if strings.Contains(out, "Type your own answer") {
		t.Fatalf("offers an answer the daemon refuses:\n%s", out)
	}
	if f := os.Getenv("SMITHY_TUI_SHOT"); f != "" {
		_ = os.WriteFile(f, []byte(out), 0o600)
	}
	m = typeIn(m, "hmm")
	m = chatStep(m, ckey("down"))
	m = chatStep(m, ckey("down"))
	chatStep(m, ckey("enter"))
	if len(*got) != 1 || (*got)[0] != "intake:idea-0011223344556677=no" {
		t.Fatalf("decide %v", *got)
	}
}

// A plan that can be changed takes words too, and all of it is a key away.
func TestAPlanIsReadWholeAndChangedInTheTUI(t *testing.T) {
	t.Parallel()
	m, got := askScene()
	d := planAsk(3)
	d.ID, d.Options, d.Other, d.Detail = "intake:idea-0011223344556677/plan-1-aabb", []string{"Approve", "Manual", "Cancel"}, true, "# Plan: dark mode\n\n## 1. Toggle\n\n### Problem\n"
	for i := range 80 {
		d.Detail += fmt.Sprintf("Line %d of the spec.\n", i+1)
	}
	m.pending = []api.Decision{d}
	m = chatStep(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "Approve") || !strings.Contains(out, "Type a change to it") || !strings.Contains(out, "ctrl+o whole plan") {
		t.Fatalf("plan:\n%s", out)
	}
	m = chatStep(m, ckey("ctrl+o"))
	if out := screen(m); !strings.Contains(out, "1. Toggle") || strings.Contains(out, "Approve") || strings.Contains(out, "Line 80 ") {
		t.Fatalf("whole plan:\n%s", out)
	}
	m = chatStep(m, ckey("end"))
	if out := screen(m); !strings.Contains(out, "Line 80 of the spec.") {
		t.Fatalf("its end:\n%s", out)
	}
	m = chatStep(m, ckey("enter")) // answers nothing from here
	m = chatStep(m, ckey("esc"))
	m = typeIn(m, "use Bun")
	chatStep(m, ckey("enter"))
	if len(*got) != 1 || (*got)[0] != d.ID+"=use Bun" {
		t.Fatalf("decide %v", *got)
	}
}

func TestAPlanCutByAShortWindowSaysSo(t *testing.T) {
	t.Parallel()
	m, _ := askScene()
	m.pending = []api.Decision{planAsk(12)}
	m.height = 24
	m = chatStep(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "more lines: make the window taller") {
		t.Fatalf("hides tasks silently:\n%s", out)
	}
}

func TestChillShowsAPlanWhole(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.pending = []api.Decision{planAsk(3)}
	m.openAsk()
	if out := screen(m); !strings.Contains(out, "3. Task number 3") || !strings.Contains(out, "2  no") || strings.Contains(out, "Other…") {
		t.Fatalf("plan over /chill:\n%s", out)
	}
	m.pending = []api.Decision{planAsk(12)}
	m.openAsk()
	if out := screen(m); !strings.Contains(out, "more lines: leave /chill to read them") || !strings.Contains(out, "2  no") {
		t.Fatalf("long plan over /chill:\n%s", out)
	}
}
