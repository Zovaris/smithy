package auto

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The clock of a Docker machine is corrected while it runs, and the start time ps gives moves with it. The
// loop then took itself for dead and lost the reports it had to send.
func TestAStartDoesNotMoveWithTheClock(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("sys/kernel/random/boot_id", "b00t\n")
	write("7/stat", "7 (a) b) (c) S 1 7 7 0 -1 4194560 1 0 0 0 1 2 3 4 20 0 9 0 681838 100 200\n")
	write("8/stat", "8 (cut)\n")
	if got := bootStart(dir, 7); got != "boot:b00t:681838" {
		t.Errorf("start %q", got)
	}
	if got := bootStart(dir, 8) + bootStart(dir, 9); got != "" {
		t.Errorf("a start from nothing: %q", got)
	}
}

func TestAliveAsKnowsAProcessAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no start time there")
	}
	pid := os.Getpid()
	if s := procStart(pid); s == "" || runtime.GOOS == "linux" && !strings.HasPrefix(s, ticksPrefix) || !AliveAs(pid, s) {
		t.Errorf("not itself: %q", s)
	}
	if _, err := exec.LookPath("ps"); err == nil && !AliveAs(pid, psStart(pid)) {
		t.Error("a start written by an older smithy does not count")
	}
	if AliveAs(pid, ticksPrefix+"b00t:1") || AliveAs(pid, "Mon Jan 1 00:00:00 2001") {
		t.Error("another process with this pid counts")
	}
}

// The orchestrator can end without its report. Its card has the pull request, so the loop reports it.
func TestAPullRequestNobodyReportedIsKept(t *testing.T) {
	h := home(t)
	tasks := filepath.Join(h, "plans", "shop", "auto-1")
	batch := filepath.Join(h, "warden", "shop-auto-1")
	for _, d := range []string{tasks, batch} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	card := func(state string) {
		t.Helper()
		for name, s := range map[string]string{"batch.json": `{"tasks_dir":"` + tasks + `"}`, "auto-1-01.json": `{"state":"` + state + `","pr":"https://pr/2"}`} {
			if err := os.WriteFile(filepath.Join(batch, name), []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	planned(t)
	if err := update(func(st *State) error {
		st.Launched = map[string][]Launch{day(now()): {{Source: "fake", Key: "a", ID: "T-a", Batch: "auto-1", Dir: tasks, Item: "01", At: now()}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sv := &Server{Log: func(string) {}}
	kept := func() []WaitingReport {
		t.Helper()
		sv.keepUnsaid()
		sv.keepUnsaid() // twice changes nothing
		st, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		return st.Reports
	}
	card("pr_open")
	if got := kept(); len(got) != 0 {
		t.Fatalf("kept before it is ready: %+v", got)
	}
	card("ready")
	got := kept()
	if len(got) != 1 || got[0].ID != "a" || got[0].State != "ready" || got[0].PR != "https://pr/2" {
		t.Fatalf("kept %+v", got)
	}
	if err := recordReport("fake", "a", "ready", "https://pr/2", ""); err != nil {
		t.Fatal(err)
	}
	if err := update(func(st *State) error { st.Reports = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := kept(); len(got) != 0 {
		t.Fatalf("kept again after it was said: %+v", got)
	}
}

// Try again pressed while the run is still ending counts when it has ended, whatever its late report and
// the next poll say about the issue's status.
func TestTryAgainOutlivesTheLateReport(t *testing.T) {
	h := home(t)
	tasks := filepath.Join(h, "plans", "shop", "auto-1")
	batch := filepath.Join(h, "warden", "shop-auto-1")
	for p, s := range map[string]string{
		filepath.Join(batch, "batch.json"):     `{"tasks_dir":"` + tasks + `"}`,
		filepath.Join(batch, "auto-1-01.json"): `{"state":"building"}`,
		filepath.Join(tasks, "01-a.md"):        "# 01 · A\nStatus: doing\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	planned(t)
	if err := update(func(st *State) error {
		st.Launched = map[string][]Launch{day(now()): {{Source: "fake", Key: "a", ID: "T-a", Title: "A", Batch: "auto-1", Dir: tasks, Item: "01", At: now()}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if id, err := Again("shop-auto-1", "auto-1-01"); err != nil || id != "T-a" {
		t.Fatalf("%q %v", id, err)
	}
	if err := recordReport("fake", "a", "blocked", "", "In Progress"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Settings{{Statuses: []string{"Approved"}}, {Label: "auto"}} {
		st, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		st.again(s, Issue{Source: "fake", Key: "a", Status: "In Progress"})
		st.flushPending(s)
		if !st.queued("fake", "a") || len(st.Pending) != 0 || st.Queue[len(st.Queue)-1].Pressed {
			t.Errorf("with statuses %v: queue %+v, pending %+v", s.Statuses, st.Queue, st.Pending)
		}
	}
}
