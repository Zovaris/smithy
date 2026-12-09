package chat

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// fakePick is a folder on main with no PR, in a repo with two PRs.
type fakePick struct {
	fakePR
	numbers []int
	listed  int
}

func (f *fakePick) PR(_ context.Context, _, _ string, _ bool) (api.PRView, error) {
	return api.PRView{Branch: "main", Head: "aaaaaaa", Base: "origin/main", BaseSHA: "aaaaaaa", Commits: []api.PRCommit{}, Files: []api.PRFile{}}, nil
}

func (f *fakePick) PRs(context.Context, string) (api.PRList, error) {
	f.listed++
	return api.PRList{PRs: []api.PRSummary{
		{Number: 12, Title: "Add the picker", State: "OPEN", Head: "feat/pick", Base: "main", Author: "ana"},
		{Number: 7, Title: "Old work", State: "MERGED", Head: "old", Base: "main", Author: "bo"},
	}}, nil
}

func (f *fakePick) PROf(ctx context.Context, id string, n int, commit string, refresh bool) (api.PRView, error) {
	f.numbers = append(f.numbers, n)
	v, err := f.fakePR.PR(ctx, id, commit, refresh)
	v.PR.Number, v.Branch = n, "feat/pick"
	return v, err
}

func TestPRWithoutAPROpensThePicker(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	f := &fakePick{}
	m.cfg = f
	m = cpress(typeIn(m, "/pr"), ckey("enter"))
	out := screen(m)
	if f.listed != 1 || !strings.Contains(out, "#12") || !strings.Contains(out, "Add the picker") || !strings.Contains(out, "#7") || !strings.Contains(out, "merged") {
		t.Fatalf("a branch with no PR lists the repo's PRs:\n%s", out)
	}
	m = cpress(cpress(m, ckey("down")), ckey("enter"))
	if len(f.numbers) != 1 || f.numbers[0] != 7 || m.prv.pick != nil {
		t.Fatalf("enter reviews the picked PR: %v", f.numbers)
	}
	if out := screen(m); !strings.Contains(out, "#7") || !strings.Contains(out, "a.go") {
		t.Fatalf("PR #7 review:\n%s", out)
	}
	m = cpress(m, ckey("p"))
	if m.prv.pick == nil {
		t.Fatalf("p opens the picker again")
	}
	x, y := cellOf(t, m, "#12", 0)
	m = cpress(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if n := f.numbers[len(f.numbers)-1]; n != 12 {
		t.Fatalf("a click on a PR reviews it: %v", f.numbers)
	}
}

func TestPRNumberOpensItDirectly(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	f := &fakePick{}
	m.cfg = f
	m = cpress(typeIn(m, "/pr 12"), ckey("enter"))
	if len(f.numbers) != 1 || f.numbers[0] != 12 || f.listed != 0 || m.overlay != overlayPR {
		t.Fatalf("/pr 12 reviews #12 without the picker: %v listed %d", f.numbers, f.listed)
	}
	m = cpress(m, ckey("r"))
	if f.numbers[len(f.numbers)-1] != 12 {
		t.Fatalf("refresh keeps the number: %v", f.numbers)
	}
}

func TestPRWithAPRSkipsThePicker(t *testing.T) {
	t.Parallel()
	m, f := prView(t)
	if m.prv.pick != nil || len(f.refresh) != 1 {
		t.Fatalf("the session branch's PR shows as before")
	}
}
