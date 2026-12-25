package daemon

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// restarted is a daemon that starts over what another one left: a session in the middle of a turn that
// asked every question in ids.
func restarted(t *testing.T, ids ...string) *Server {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Append(KindSessionStarted, "s-1", Session{ID: "s-1", Agent: "claude", Dir: t.TempDir(), Title: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Append(KindSessionStatus, "s-1", map[string]string{"status": StatusWorking}); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		session := "s-1"
		if strings.HasPrefix(id, "workflow:") {
			session = ""
		}
		if err := sv.askDecision(Decision{ID: id, Question: "Go on with " + id + "?", Options: []string{"commit", "not yet"}, Session: session}); err != nil {
			t.Fatal(err)
		}
	}
	if sv, err = New(st, testToken, nil, nil); err != nil {
		t.Fatal(err)
	}
	return sv
}

func TestARestartClosesTheQuestionsNobodyWaitsFor(t *testing.T) {
	sv := restarted(t, "perm:s-1/1", "ask:mcp-1", "guard:1", "workflow:w:1")
	if p := sv.Pending(); len(p) != 0 {
		t.Fatalf("still open: %+v", p)
	}
	for id, d := range sv.decisions {
		if d.Outcome == nil || d.Outcome.Answer != cutAnswer || d.Outcome.By != "smithy" {
			t.Errorf("%s: %+v", id, d.Outcome)
		}
	}
	if s, _ := sv.session("s-1"); s.Status != StatusFailed || s.Detail != cutDetail {
		t.Fatalf("%s %q", s.Status, s.Detail)
	}
}

func TestARestartKeepsTheQuestionsThatStillWork(t *testing.T) {
	const pr, model = "pr:x/abc/1", "model:claude/1"
	sv := restarted(t, "perm:s-1/1", pr, model)
	if p := sv.Pending(); len(p) != 2 {
		t.Fatalf("open: %+v", p)
	}
	s, _ := sv.session("s-1")
	if s.Status != StatusNeedsYou || s.Detail != "Go on with "+pr+"?" {
		t.Fatalf("%s %q", s.Status, s.Detail)
	}
	if _, err := sv.SetSessionModel("s-1", "opus", ""); err != nil {
		t.Fatalf("no turn runs, so the model can change: %v", err)
	}
	routed := []string{}
	sv.Route = func(d Decision, _ Outcome) error { routed = append(routed, d.ID); return nil }
	for i, id := range []string{pr, model} {
		if _, err := sv.Answer(id, "commit", "me"); err != nil {
			t.Fatal(err)
		}
		want := []string{StatusNeedsYou, StatusFailed}[i]
		if s, _ := sv.session("s-1"); s.Status != want {
			t.Fatalf("after %s: %s, want %s", id, s.Status, want)
		}
	}
	if len(routed) != 2 {
		t.Fatalf("carried out %v", routed)
	}
}

func TestAMessageTakesACutSessionBackToWork(t *testing.T) {
	sv := restarted(t, "pr:x/abc/1")
	answering(sv, "Here I am.")
	if err := sv.SendSession("s-1", "go on", "me"); err != nil {
		t.Fatal(err)
	}
	if s, _ := sv.session("s-1"); s.Status == StatusNeedsYou {
		t.Fatal("it works and still says it waits")
	}
	eventually(t, "the turn ends", func() bool { s, _ := sv.session("s-1"); return s.Status == StatusDone })
}

// An answer that is not one of the options closes the question all the same when the asker gave up.
func TestAQuestionNobodyAnsweredCloses(t *testing.T) {
	sv := restarted(t)
	if err := sv.askDecision(Decision{ID: "perm:s-1/9", Question: "Commit?", Options: []string{"commit", "not yet"}, Session: "s-1"}); err != nil {
		t.Fatal(err)
	}
	sv.closeAnswered("perm:s-1/9", "deny", "smithy")
	if p := sv.Pending(); len(p) != 0 {
		t.Fatalf("still open: %+v", p)
	}
}
