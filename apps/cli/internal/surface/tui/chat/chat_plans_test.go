package chat

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

type plansSessions struct {
	fakeSettings
	asked []string
}

func (f *plansSessions) Plans(context.Context) (api.PlanList, error) {
	f.asked = append(f.asked, "list")
	return api.PlanList{Home: "/h/plans", Plans: []api.PlanInfo{
		{Repo: "smithy", Name: "v029", Title: "Plans in the harness", Updated: time.Now().Add(-2 * time.Hour), Total: 3, Counts: map[string]int{"done": 1, "doing": 1, "todo": 1}, Blocked: 1},
		{Repo: "atlas", Name: "search", Total: 1, Counts: map[string]int{"done": 1}},
	}}, nil
}

func (f *plansSessions) Plan(_ context.Context, repo, plan string) (api.Plan, error) {
	f.asked = append(f.asked, repo+"/"+plan)
	if plan != "v029" {
		return api.Plan{}, errors.New("no plan")
	}
	return api.Plan{Info: api.PlanInfo{Repo: repo, Name: plan, Title: "Plans in the harness", Total: 3},
		Spec: "# Plans in the harness\n\nRead-only.\n",
		Tasks: []api.TaskCard{
			{File: "/h/plans/smithy/v029/01-api.md", NN: "01", Title: "Plans API", Status: "done", PR: "https://github.com/o/r/pull/7", PRURL: "https://github.com/o/r/pull/7"},
			{File: "/h/plans/smithy/v029/02-tui.md", NN: "02", Title: "TUI view", Status: "doing"},
			{File: "/h/plans/smithy/v029/03-web.md", NN: "03", Title: "Web view", Status: "todo", Blocked: true, Blockers: []string{"02"}},
		}}, nil
}

func (f *plansSessions) PlanFile(_ context.Context, repo, plan, file string) (api.PlanFile, error) {
	f.asked = append(f.asked, repo+"/"+plan+"/"+file)
	if file == "spec.md" {
		return api.PlanFile{Name: file, Text: "# spec.md\n\nBody of spec.md\n", Title: "spec.md", Fields: [][2]string{}, Body: "Body of spec.md\n"}, nil
	}
	return api.PlanFile{Name: file, Text: "# 02 · TUI view\nStatus: doing\nBlocked by: 01\n\nBody of " + file + "\n", Title: "02 · TUI view",
		Fields: [][2]string{{"Status", "doing"}, {"Blocked by", "01"}}, Body: "Body of " + file + "\n"}, nil
}

func plainMarkdown(t *testing.T) {
	old := planMarkdown
	planMarkdown = func(_ kit.Theme, src string, _ int) (string, bool) { return "MD:" + src, true }
	t.Cleanup(func() { planMarkdown = old })
}

func TestPlansListOpensAPlanThenATaskFile(t *testing.T) {
	plainMarkdown(t)
	f := &plansSessions{}
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.cfg = f
	m = typeIn(m, "/plans")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayPlans {
		t.Fatalf("overlay %v", m.overlay)
	}
	for _, s := range []string{"Plans", "smithy/v029", "Plans in the harness", "1/3", "atlas/search", "2h ago"} {
		if !strings.Contains(out, s) {
			t.Fatalf("list has no %q:\n%s", s, out)
		}
	}
	m = cpress(m, ckey("enter"))
	out = screen(m)
	for _, s := range []string{"spec.md", "Plans API", "TUI view", "Web view", "blocked", "#7", "doing"} {
		if !strings.Contains(out, s) {
			t.Fatalf("plan has no %q:\n%s", s, out)
		}
	}
	m = cpress(m, ckey("enter"))
	if out = screen(m); !strings.Contains(out, "MD:# spec.md") || f.asked[len(f.asked)-1] != "smithy/v029/spec.md" {
		t.Fatalf("spec not rendered:\n%s", out)
	}
	m = cpress(m, ckey("esc"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if out = screen(m); !strings.Contains(out, "MD:Body of 02-tui.md") || f.asked[len(f.asked)-1] != "smithy/v029/02-tui.md" {
		t.Fatalf("task file %v:\n%s", f.asked, out)
	}
	if !regexp.MustCompile(`Status\s+doing`).MatchString(out) || !regexp.MustCompile(`Blocked by\s+01`).MatchString(out) || strings.Contains(out, "MD:# 02") {
		t.Fatalf("header not a block of its own:\n%s", out)
	}
	if strings.Index(out, "02 · TUI view") > strings.Index(out, "Status") || strings.Index(out, "Blocked by") > strings.Index(out, "MD:Body") {
		t.Fatalf("header out of order:\n%s", out)
	}
	m = cpress(m, ckey("esc"))
	if m.plans.file != nil || m.plans.plan == nil {
		t.Fatal("esc did not go back to the plan")
	}
	m = cpress(m, ckey("esc"))
	if m.plans.plan != nil || m.overlay != overlayPlans {
		t.Fatal("esc did not go back to the list")
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayNone {
		t.Fatal("esc did not close /plans")
	}
}

func TestPlansShowsWhyItCannotRead(t *testing.T) {
	m := newChatTest(0)
	m.width, m.height = 120, 30
	m.cfg = &plansSessions{}
	m = typeIn(m, "/plans")
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "no plan") {
		t.Fatalf("no error shown:\n%s", out)
	}
}

func TestPRLabelIsItsNumber(t *testing.T) {
	for in, want := range map[string]string{"https://github.com/o/r/pull/414": "#414", "#12": "#12", "": "", "https://x.dev/a": "https://x.dev/a"} {
		if got := prLabel(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
