package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func previewScene(t *testing.T) chatView {
	t.Helper()
	m, _ := askScene()
	m.setPending([]api.Decision{{ID: "ask:p", Question: "Which page?", Other: true,
		Options:  []string{"/dashboard — old default", "/home — new page", "/later"},
		Previews: []string{"", "# Home\n```diff\n-old\n+new\n```", ""}}})
	m.openAsk()
	return m
}

func TestAskMarksOnlyOptionsWithAPreview(t *testing.T) {
	t.Parallel()
	m := previewScene(t)
	for _, l := range strings.Split(screen(m), "\n") {
		if strings.Contains(l, previewMark) && !strings.Contains(l, "/home") {
			t.Fatalf("preview mark on the wrong row: %q", l)
		}
	}
	if strings.Count(screen(m), previewMark) != 1 {
		t.Fatalf("one option has a preview, so one mark:\n%s", screen(m))
	}
}

func TestAskPreviewOpensOnCursorAndClosesWhenItMoves(t *testing.T) {
	t.Parallel()
	m := previewScene(t)
	if strings.Contains(screen(m), "+new") {
		t.Fatal("the cursor rests on an option without a preview, yet one shows")
	}
	m = chatStep(m, ckey("down"))
	if !strings.Contains(screen(m), "+new") || !strings.Contains(screen(m), "preview · /home") {
		t.Fatalf("the cursor on /home opens its preview:\n%s", screen(m))
	}
	m = chatStep(m, ckey("down"))
	if strings.Contains(screen(m), "+new") {
		t.Fatalf("moving the cursor closes it:\n%s", screen(m))
	}
}

func TestAskPreviewOpensOnHoverAndClosesOnMouseOut(t *testing.T) {
	t.Parallel()
	m := previewScene(t)
	y := -1
	for i, l := range strings.Split(screen(m), "\n") {
		if strings.Contains(l, previewMark) {
			y = i
		}
	}
	m = chatStep(m, tea.MouseMotionMsg{X: 10, Y: y})
	if !strings.Contains(screen(m), "+new") {
		t.Fatalf("hovering /home opens its preview:\n%s", screen(m))
	}
	m = chatStep(m, tea.MouseMotionMsg{X: 10, Y: 1})
	if strings.Contains(screen(m), "+new") {
		t.Fatalf("mouse out closes it:\n%s", screen(m))
	}
}
