package auto

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

type failingSource struct {
	fakeSource
	fail bool
}

func (f *failingSource) Report(id, state, pr string) error {
	if f.fail {
		return errors.New("tracker down")
	}
	return f.fakeSource.Report(id, state, pr)
}

// keyless sets up linear as a source only the loop can open, with TES-1 launched from it.
func keyless(t *testing.T) {
	t.Helper()
	home(t)
	t.Setenv("SMITHY_WARDEN_ITEM", "")
	was, had := Sources["linear"]
	Sources["linear"] = func(Settings) (Source, error) {
		return nil, fmt.Errorf("linear: no API key: %w", ErrNoAccess)
	}
	t.Cleanup(func() {
		if delete(Sources, "linear"); had {
			Sources["linear"] = was
		}
	})
	if err := config.Set(config.UserFile(), "auto.sources", "linear"); err != nil {
		t.Fatal(err)
	}
	if err := update(func(st *State) error {
		st.Launched = map[string][]Launch{"2026-01-01": {{Source: "linear", Key: "uuid-1", ID: "TES-1", At: now()}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func waiting(t *testing.T) []WaitingReport {
	t.Helper()
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return st.Reports
}

func TestAReportWithoutTheKeyIsSentByTheLoop(t *testing.T) {
	keyless(t)
	if rc := Main([]string{"report", "linear:TES-1", "started"}); rc != 3 || len(waiting(t)) != 0 {
		t.Fatalf("no loop runs: rc %d, kept %v", rc, waiting(t))
	}
	sv := &Server{hb: Heartbeat{PID: os.Getpid(), Every: 60}}
	if err := sv.beat(); err != nil {
		t.Fatal(err)
	}
	for _, a := range [][]string{{"started"}, {"started"}, {"completed", "--pr", "https://pr/1"}} {
		if rc := Main(append([]string{"report", "linear:TES-1"}, a...)); rc != 0 {
			t.Fatalf("report %v: rc %d", a, rc)
		}
	}
	if rc := Main([]string{"report", "linear:TES-2", "started"}); rc != 3 {
		t.Fatalf("an issue the loop never launched: rc %d", rc)
	}
	if rc := Main([]string{"report", "linear:TES-1", "exploded"}); rc == 0 {
		t.Fatal("unknown state kept")
	}
	if got := waiting(t); len(got) != 2 {
		t.Fatalf("kept %+v, want started and completed once each", got)
	}

	src := &failingSource{fakeSource: fakeSource{name: "linear"}, fail: true}
	sv.sendReports([]Source{&fakeSource{name: "github"}}) // linear can't be opened now: they wait
	sv.sendReports([]Source{src})
	if got := waiting(t); len(got) != 2 || got[0].Tries != 1 || got[1].Tries != 0 {
		t.Fatalf("after a failure %+v: the first is tried again and the second waits for it", got)
	}
	src.fail = false
	sv.sendReports([]Source{src})
	sv.sendReports([]Source{src})
	if want := []string{"TES-1 started ", "TES-1 completed https://pr/1"}; !slices.Equal(src.reported, want) || len(waiting(t)) != 0 {
		t.Fatalf("sent %q, left %+v", src.reported, waiting(t))
	}
	if st, _ := Load(); st.launch("linear", "TES-1").Ended.IsZero() {
		t.Fatal("the sent completed report did not end the run")
	}
}

func TestAReportThatNeverGoesThroughIsDropped(t *testing.T) {
	keyless(t)
	if err := update(func(st *State) error {
		st.Reports = []WaitingReport{{Source: "linear", ID: "TES-1", State: "blocked", Tries: maxReportTries - 1}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	(&Server{}).sendReports([]Source{&failingSource{fakeSource: fakeSource{name: "linear"}, fail: true}})
	if got := waiting(t); len(got) != 0 {
		t.Fatalf("still kept: %+v", got)
	}
}
