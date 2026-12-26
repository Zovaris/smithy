package linear

import (
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func fakeTeam(t *testing.T, settings map[string]string) *testkit.Linear {
	t.Helper()
	setup(t, settings)
	f := &testkit.Linear{Triage: true, States: []string{"Backlog/backlog", "Later/backlog", "Todo/unstarted", "Triage/triage"}}
	srv := httptest.NewServer(f)
	old := Endpoint
	Endpoint = srv.URL
	t.Cleanup(func() { Endpoint = old; srv.Close() })
	return f
}

func TestCreatePlacesIssuesInTriageElseBacklogNeverInAnApprovedStatus(t *testing.T) {
	for _, c := range []struct {
		name     string
		triage   bool
		statuses []string
		want     string
	}{
		{"triage", true, nil, "Triage"},
		{"triage off", false, nil, "Backlog"},
		{"triage approves", true, []string{"triage"}, "Backlog"},
		{"backlog approves too", true, []string{"Triage", "Backlog"}, "Later"},
		{"all approve", true, []string{"Triage", "Backlog", "Later"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := fakeTeam(t, nil)
			f.Triage = c.triage
			id, url, err := Create(NewIssue{Team: "TK", Title: "T", Body: "B", Avoid: c.statuses})
			if c.want == "" {
				if err == nil || !strings.Contains(err.Error(), "auto.statuses") {
					t.Fatalf("error %v", err)
				}
				return
			}
			if err != nil || id != "TK-1" || !strings.Contains(url, "/TK-1/") {
				t.Fatalf("%q %q %v", id, url, err)
			}
			if got := f.Issues()[0]; got.State != c.want || !slices.Equal(got.Labels, []string{"intake"}) || got.Title != "T" || got.Body != "B" {
				t.Fatalf("created %+v", got)
			}
		})
	}
}

func TestCreateUsesTheTeamsLabelAndTheConfiguredProject(t *testing.T) {
	f := fakeTeam(t, nil)
	f.Labels, f.Projects = []string{"Intake"}, []string{"Shop"}
	if _, _, err := Create(NewIssue{Team: "TK", Title: "T", Projects: []string{"Elsewhere", "Shop"}}); err != nil {
		t.Fatal(err)
	}
	if got := f.Issues()[0]; got.Project != "Shop" || !slices.Equal(got.Labels, []string{"Intake"}) || len(f.Labels) != 1 {
		t.Fatalf("created %+v, labels %v", got, f.Labels)
	}
	if _, _, err := Create(NewIssue{Team: "NO", Title: "T"}); err == nil {
		t.Fatal("an unknown team was accepted")
	}
}

func TestALostAnswerIsNoFailure(t *testing.T) {
	f := fakeTeam(t, nil)
	f.Labels = []string{"intake"}
	f.Fault = func(n int) string { return map[int]string{1: "lost", 2: "error"}[n] }
	if id, _, err := Create(NewIssue{Team: "TK", Title: "T"}); err != nil || id != "TK-1" {
		t.Fatalf("%q %v", id, err)
	}
	if _, _, err := Create(NewIssue{Team: "TK", Title: "U"}); err == nil || !strings.Contains(err.Error(), "cannot create") {
		t.Fatalf("a refused issue: %v", err)
	}
	if n := len(f.Issues()); n != 1 {
		t.Fatalf("%d issues", n)
	}
}

func TestTheTeamIsTheProjectsFirst(t *testing.T) {
	setup(t, map[string]string{"linear.team": "eng, OPS"})
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.Mkdir(filepath.Join(repo, ".smithy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".smithy", "config.json"), []byte(`{"linear":{"team":"shop"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{"": "ENG", t.TempDir(): "ENG", repo: "SHOP"} {
		if got, err := Team(dir); err != nil || got != want {
			t.Fatalf("%q: %q %v, want %s", dir, got, err, want)
		}
	}
	t.Setenv("LINEAR_API_KEY", "")
	if got, err := Team(""); err != nil || got != "" {
		t.Fatalf("without a key %q %v", got, err)
	}
}

// Issues from ideas pass the linear.states filter, and still wait for a person with auto.mode all.
func TestCreatedIssuesDoNotQualifyUntilApproved(t *testing.T) {
	f := fakeTeam(t, map[string]string{"linear.team": "TK", "linear.states": "triage,backlog,unstarted"})
	s := auto.Settings{Mode: "all", Label: "auto", Statuses: []string{"Approved"}}
	for range 3 {
		if _, _, err := Create(NewIssue{Team: "TK", Title: "T", Avoid: s.Statuses}); err != nil {
			t.Fatal(err)
		}
	}
	src, err := Open(s)
	if err != nil {
		t.Fatal(err)
	}
	poll := func() (ids []string) {
		t.Helper()
		qs, err := auto.Poll(s, []auto.Source{src}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range qs {
			ids = append(ids, q.ID)
		}
		return ids
	}
	if got := poll(); len(got) != 0 {
		t.Fatalf("queued by itself: %v", got)
	}
	f.Edit("TK-1", func(i *testkit.LinearIssue) { i.State, i.StateType = "Approved", "unstarted" })
	f.Edit("TK-2", func(i *testkit.LinearIssue) { i.Labels = append(i.Labels, "auto") })
	f.Edit("TK-3", func(i *testkit.LinearIssue) { i.State, i.StateType = "Todo", "unstarted" })
	if got := poll(); !slices.Equal(got, []string{"TK-1", "TK-2"}) {
		t.Fatalf("queued %v after approving TK-1 by status and TK-2 by label", got)
	}
}

// Ready goes to a review status that means nothing else to smithy, completed closes, and what Linear's
// own GitHub integration closed already stays as it is.
func TestReadyWaitsInReviewAndMergedIsDone(t *testing.T) {
	const pr = "https://github.com/o/r/pull/5"
	for _, c := range []struct {
		name   string
		states []string
		want   string
	}{
		{"a review status", []string{"In Progress/started", "In Review/started"}, "In Review"},
		{"none", []string{"In Progress/started"}, "In Progress"},
		{"the spec step's", []string{"In Progress/started", "Spec in review/started"}, "In Progress"},
		{"an approving one", []string{"In Progress/started", "Reviewed/started"}, "In Progress"},
		{"not a started one", []string{"In Progress/started", "To review/unstarted"}, "In Progress"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := fakeTeam(t, map[string]string{"linear.team": "TK"})
			f.States = slices.Concat(c.states, []string{"Triage/triage", "Done/completed"})
			if _, _, err := Create(NewIssue{Team: "TK", Title: "T"}); err != nil {
				t.Fatal(err)
			}
			src, err := Open(auto.Settings{Statuses: []string{"Reviewed"}, SpecStatuses: []string{"Accepted"}, SpecReview: "Spec in review"})
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range []struct{ state, pr, want string }{{"started", "", "In Progress"}, {"ready", pr, c.want}, {"completed", pr, "Done"}} {
				if err := src.Report("TK-1", step.state, step.pr); err != nil {
					t.Fatal(err)
				}
				if got := f.Issues()[0]; got.State != step.want {
					t.Fatalf("%s: %+v", step.state, got)
				}
			}
			n := len(f.Issues()[0].Comments)
			for _, again := range []string{"completed", "ready"} {
				if err := src.Report("TK-1", again, ""); err != nil || f.Issues()[0].State != "Done" {
					t.Fatalf("%s on a done issue: %v %+v", again, err, f.Issues()[0])
				}
			}
			if got := f.Issues()[0]; len(got.Comments) > n+1 {
				t.Fatalf("comments %q", got.Comments)
			}
		})
	}
}
