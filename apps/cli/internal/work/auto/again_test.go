package auto

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// movingSource is a fakeSource that moves its first issue on a report, as Linear does.
type movingSource struct {
	*fakeSource
	moved string
}

func (m *movingSource) Moved() string { return m.moved }
func (m *movingSource) Report(id, state, pr string) error {
	m.moved = map[string]string{"started": "In Progress", "completed": "Done"}[state]
	if m.moved != "" {
		m.issues[0].Status = m.moved
	}
	return m.fakeSource.Report(id, state, pr)
}

func approvedSettings() Settings {
	s := defaults()
	s.Statuses = []string{"Approved", "Ready for Dev"}
	return s
}

func TestQualifiedIsAnyRule(t *testing.T) {
	t.Parallel()
	s := approvedSettings()
	for name, c := range map[string]struct {
		i    Issue
		want bool
	}{
		"label only":  {Issue{Labels: []string{"auto"}, Status: "Todo"}, true},
		"status only": {Issue{Status: "approved"}, true},
		"both":        {Issue{Labels: []string{"auto"}, Status: "Ready for Dev"}, true},
		"neither":     {Issue{Labels: []string{"bug"}, Status: "Todo"}, false},
		"no status":   {Issue{Labels: []string{"bug"}}, false},
	} {
		if got := s.Qualified(c.i); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if defaults().Qualified(Issue{Status: "Approved"}) {
		t.Error("a status qualified with auto.statuses unset")
	}
}

func TestStatusesSetting(t *testing.T) {
	home(t)
	if s, err := LoadSettings(); err != nil || s.Statuses != nil {
		t.Fatalf("default = %q %v, want none", s.Statuses, err)
	}
	if err := config.Set(config.UserFile(), "auto.statuses", " Approved, Ready for Dev ,"); err != nil {
		t.Fatal(err)
	}
	if s, err := LoadSettings(); err != nil || !reflect.DeepEqual(s.Statuses, []string{"Approved", "Ready for Dev"}) {
		t.Fatalf("statuses = %q %v", s.Statuses, err)
	}
}

func TestPollQueuesEachQualifiedIssueOnce(t *testing.T) {
	home(t)
	src := &fakeSource{name: "fake", issues: []Issue{
		{ID: "1", Labels: []string{"auto"}, Status: "Todo"},
		{ID: "2", Status: "Approved"},
		{ID: "3", Labels: []string{"auto"}, Status: "Approved"},
		{ID: "4", Status: "Todo"},
		{ID: "5", Labels: []string{"auto"}, Status: "Done", Watch: true},
	}}
	if got := pollIDs(t, approvedSettings(), src); got != "1 2 3" {
		t.Fatalf("first poll queued %q", got)
	}
	if got := pollIDs(t, approvedSettings(), src); got != "" {
		t.Fatalf("second poll queued %q", got)
	}
}

func pollIDs(t *testing.T, s Settings, src Source) string {
	t.Helper()
	got, err := Poll(s, []Source{src}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, q := range got {
		ids = append(ids, q.ID)
	}
	return strings.Join(ids, " ")
}

// approval is one approved issue in a source that moves it, with the steps a test walks it through.
type approval struct {
	t     *testing.T
	src   *movingSource
	plans string
}

func newApproval(t *testing.T) *approval {
	home(t)
	a := &approval{t, &movingSource{fakeSource: &fakeSource{name: "fake", issues: []Issue{{Key: "u7", ID: "TK-7", Title: "fix", Status: "Approved"}}}}, t.TempDir()}
	a.poll(1, "first approval")
	return a
}

func (a *approval) poll(want int, what string) {
	a.t.Helper()
	if got := pollIDs(a.t, approvedSettings(), a.src); (got == "TK-7") != (want == 1) {
		a.t.Fatalf("%s: queued %q, want %d", what, got, want)
	}
}

func (a *approval) status(s string) { a.src.issues[0].Status = s }

func (a *approval) take() Launch {
	a.t.Helper()
	r, err := Take(approvedSettings(), 0, func(slug string) (string, error) {
		d := filepath.Join(a.plans, slug)
		return d, os.MkdirAll(d, 0o755)
	})
	if err != nil || r.Count != 1 {
		a.t.Fatalf("take = %+v %v", r, err)
	}
	st, _ := Load()
	return *st.launch("fake", "u7")
}

func (a *approval) report(state string) {
	a.t.Helper()
	if err := Report([]Source{a.src}, "fake:TK-7", state, ""); err != nil {
		a.t.Fatal(err)
	}
}

func TestReapprovedAfterDoneOrBlockedQueuesOnce(t *testing.T) {
	for _, end := range []string{"completed", "blocked"} {
		t.Run(end, func(t *testing.T) {
			a := newApproval(t)
			a.poll(0, "still approved while queued")
			a.take()
			a.poll(0, "still approved while launched, before the card moved")
			a.report("started")
			a.poll(0, "running")
			a.report(end)
			a.poll(0, "ended, not approved again")
			a.status("Approved")
			a.poll(1, "approved again")
			a.poll(0, "still approved, queued again")
			a.take()
			a.poll(0, "still approved, launched again")
			a.report("started")
			a.report(end)
			a.status("Approved")
			a.poll(1, "approved a third time")
		})
	}
}

// The source may never move the card (a failed move): sitting in Approved is not a new approval.
func TestEndedRunLeftInApprovedIsNotAnApproval(t *testing.T) {
	a := newApproval(t)
	a.take()
	a.report("blocked")
	a.poll(0, "blocked, the card never left Approved")
	a.status("Todo")
	a.poll(0, "a person took it out")
	a.status("Approved")
	a.poll(1, "and moved it back")
}

func TestApprovedAgainWhileQueuedIsServedByThatRun(t *testing.T) {
	a := newApproval(t)
	a.status("Todo")
	a.poll(0, "left while queued")
	a.status("Approved")
	a.poll(0, "back while queued")
	a.take()
	a.report("blocked")
	a.poll(0, "the run served that approval")
}

// An incremental source shows the move once, maybe while the run is still ending: the approval is
// kept, and dropped when the card leaves the status before the run ends.
func TestApprovedAgainDuringTheRunWaitsForItsEnd(t *testing.T) {
	a := newApproval(t)
	a.take()
	a.report("started")
	a.status("Approved")
	a.poll(0, "approved during the run")
	is := a.src.issues
	a.src.issues = nil
	a.poll(0, "still running")
	a.report2("blocked", is)
	a.poll(1, "the run ended with the card in Approved")
	a.poll(0, "once")

	a.src.issues = is
	a.take()
	a.report("started")
	a.status("Approved")
	a.poll(0, "approved during the second run")
	a.report("completed") // moves it to Done
	a.src.issues = nil
	a.poll(0, "done wins over an approval made before it")
}

// report2 reports while the source lists nothing new.
func (a *approval) report2(state string, is []Issue) {
	a.t.Helper()
	a.src.issues = is
	a.report(state)
	a.src.issues = nil
}

func TestReapprovalGivesRetriesBack(t *testing.T) {
	a := newApproval(t)
	a.take()
	if err := update(func(st *State) error {
		st.Retried = map[string]string{"fake:u7": "strong"}
		st.Requeued = map[string]int{"fake:u7": MaxRequeues}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a.report("started")
	a.report("completed")
	a.status("Approved")
	a.poll(1, "approved again")
	if st, _ := Load(); len(st.Retried)+len(st.Requeued)+len(st.Left) != 0 {
		t.Errorf("state kept %+v", st)
	}
}

func TestLabelRuleNeverQueuesTwice(t *testing.T) {
	a := newApproval(t)
	a.src.issues[0].Labels = []string{"auto"}
	a.take()
	a.report("started")
	a.report("completed")
	a.status("Todo")
	a.poll(0, "labeled and reopened outside auto.statuses")
	a.status("Approved")
	if got := pollIDs(t, defaults(), a.src); got != "" {
		t.Errorf("auto.statuses unset queued %q again", got)
	}
}

// Without a report (the orchestrator died, or an older smithy ran it) the run's own files say
// whether it is over.
func TestRunningWithoutAReport(t *testing.T) {
	a := newApproval(t)
	l := a.take()
	running := func(want bool, what string) {
		t.Helper()
		st, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if got := st.running("fake", "u7"); got != want {
			t.Errorf("%s: running = %v, want %v", what, got, want)
		}
	}
	running(true, "task file todo")
	file, _ := filepath.Glob(filepath.Join(l.Dir, "01-*.md"))
	body, _ := os.ReadFile(file[0])
	setStatus := func(s string) {
		if err := os.WriteFile(file[0], bytes.Replace(body, []byte("Status: todo"), []byte("Status: "+s), 1), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setStatus("done")
	running(false, "task file done")
	setStatus("doing")
	running(true, "task file doing")

	bd := filepath.Join(filepath.Dir(filepath.Dir(StateFile())), "warden", "b")
	if err := os.MkdirAll(bd, 0o755); err != nil {
		t.Fatal(err)
	}
	batch, _ := json.Marshal(map[string]string{"tasks_dir": l.Dir})
	os.WriteFile(filepath.Join(bd, "batch.json"), batch, 0o644)
	for state, want := range map[string]bool{"working": true, "needs_decision": true, "pr_open": true, "blocked": false, "failed": false, "ready": false, "merged": false} {
		os.WriteFile(filepath.Join(bd, l.Batch+"-01.json"), []byte(`{"state":"`+state+`"}`), 0o644)
		running(want, "card "+state)
	}
	lock, _ := json.Marshal(Session{PID: 999998, Dir: l.Dir})
	os.WriteFile(LockFile(), lock, 0o600)
	running(true, "orchestrator lock on its dir")
	os.Remove(LockFile())
	os.RemoveAll(bd)
	os.RemoveAll(l.Dir)
	running(false, "task dir gone")
}

// A state.json from before auto.statuses loads, keeps its issues queued once, and takes a new
// approval once the issue is seen outside the status.
func TestOldStateFileLoads(t *testing.T) {
	h := home(t)
	old := `{"version":1,"seen":{"fake":["u7"]},"queue":[],
 "launched":{"2026-01-01":[{"source":"fake","key":"u7","id":"TK-7","title":"fix","url":"","batch":"auto-2026-01-01-1","dir":"` + filepath.ToSlash(h) + `/gone","item":"01","at":"2026-01-01T10:00:00-05:00"}]},
 "last_poll":{"fake":"2026-01-01T10:00:00-05:00"}}`
	if err := os.WriteFile(StateFile(), []byte(old), 0o600); err != nil {
		if err = os.MkdirAll(filepath.Dir(StateFile()), 0o700); err == nil {
			err = os.WriteFile(StateFile(), []byte(old), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	src := &fakeSource{name: "fake", issues: []Issue{{Key: "u7", ID: "TK-7", Status: "Approved"}}}
	if got := pollIDs(t, approvedSettings(), src); got != "" {
		t.Fatalf("queued %q without having seen it leave", got)
	}
	src.issues[0].Status, src.issues[0].Watch = "Done", true
	pollIDs(t, approvedSettings(), src)
	src.issues[0].Status, src.issues[0].Watch = "Approved", false
	if got := pollIDs(t, approvedSettings(), src); got != "TK-7" {
		t.Fatalf("approved again queued %q", got)
	}
	st, _ := Load()
	if b, _ := json.Marshal(st.Launched["2026-01-01"][0]); strings.Contains(string(b), "ended") {
		t.Errorf("an unended launch writes ended: %s", b)
	}
	if !st.LastPoll["fake"].After(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("last poll = %v", st.LastPoll)
	}
}
