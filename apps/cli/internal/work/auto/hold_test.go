package auto

import (
	"io"
	"testing"
	"time"
)

type listSource struct {
	name   string
	issues []Issue
}

func (s listSource) Name() string                        { return s.name }
func (s listSource) Poll(time.Time) ([]Issue, error)     { return s.issues, nil }
func (s listSource) Report(string, string, string) error { return nil }

func TestAnIdeaFromChatWaitsForAPersonInEverySource(t *testing.T) {
	for _, c := range []struct {
		name   string
		s      Settings
		labels []string
		status string
		want   bool
	}{
		{"mode all", Settings{Mode: "all", Label: "auto"}, []string{"intake"}, "Backlog", false},
		{"mode all, no status", Settings{Mode: "all", Label: "auto"}, []string{"bug", "Intake"}, "", false},
		{"labeled", Settings{Mode: "labeled", Label: "auto"}, []string{"intake"}, "Triage", false},
		{"another status", Settings{Mode: "all", Label: "auto", Statuses: []string{"Approved"}}, []string{"intake"}, "Backlog", false},
		{"approved by status", Settings{Mode: "labeled", Label: "auto", Statuses: []string{"Approved"}}, []string{"intake"}, "approved", true},
		{"approved by label", Settings{Mode: "labeled", Label: "auto"}, []string{"intake", "Auto"}, "Backlog", true},
		{"label removed, mode all", Settings{Mode: "all", Label: "auto"}, nil, "Backlog", true},
		{"label removed, labeled", Settings{Mode: "labeled", Label: "auto"}, nil, "Backlog", false},
		{"intake as the opt-in label", Settings{Mode: "labeled", Label: "intake"}, []string{"intake"}, "Backlog", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, src := range []string{"linear", "github", "board"} {
				t.Setenv("SMITHY_HOME", t.TempDir())
				got, err := Poll(c.s, []Source{listSource{src, []Issue{{Key: "k", ID: "X-1", Labels: c.labels, Status: c.status}}}}, io.Discard)
				if err != nil || (len(got) == 1) != c.want {
					t.Fatalf("%s queued %+v (%v), want %v", src, got, err, c.want)
				}
			}
		})
	}
}

// An idea a person moves to auto.spec_statuses asks for its spec once and is never built from the spec
// step, whatever its labels and auto.mode; only an auto.statuses status builds it.
func TestAnIdeaGoesThroughTheSpecStep(t *testing.T) {
	for _, mode := range []string{"labeled", "all"} {
		for _, labels := range [][]string{{"intake"}, {"intake", "auto"}} {
			t.Setenv("SMITHY_HOME", t.TempDir())
			s := Settings{Mode: mode, Label: "auto", Statuses: []string{"Approved"}, SpecStatuses: []string{"Accepted"}, SpecReview: "Spec in review"}
			for _, c := range []struct {
				status        string
				queued, specs int
			}{{"Accepted", 0, 1}, {"Accepted", 0, 1}, {"Spec in review", 0, 0}, {"Backlog", 0, 0}, {"Approved", 1, 0}} {
				got, err := Poll(s, []Source{listSource{"linear", []Issue{{Key: "k", ID: "X-1", Labels: labels, Status: c.status}}}}, io.Discard)
				st, lerr := Load()
				if err != nil || lerr != nil || len(got) != c.queued || len(st.ActiveSpecs()) != c.specs {
					t.Fatalf("%s %v in %s: queued %+v, specs %+v (%v %v)", mode, labels, c.status, got, st.ActiveSpecs(), err, lerr)
				}
			}
		}
	}
}
