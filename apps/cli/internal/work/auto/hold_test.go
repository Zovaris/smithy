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
