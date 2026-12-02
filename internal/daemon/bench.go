//go:build harness

package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/internal/bench"
)

func (sv *Server) benchDir() string {
	if sv.BenchDir != "" {
		return sv.BenchDir
	}
	return bench.Dir()
}

// benchRuns lists the saved bench runs, newest first, without per-task results.
func (sv *Server) benchRuns(w http.ResponseWriter, r *http.Request) {
	rs, err := bench.Runs(sv.benchDir())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := []bench.Summary{}
	for _, x := range rs {
		out = append(out, bench.Summarize(x))
	}
	writeJSON(w, 200, out)
}

// benchCompare compares run b against run a; refs are ids, prefixes or latest~N, never paths.
func (sv *Server) benchCompare(w http.ResponseWriter, r *http.Request) {
	var runs [2]bench.Result
	for i, k := range []string{"a", "b"} {
		ref := r.URL.Query().Get(k)
		if ref == "" || strings.ContainsAny(ref, `/\`) {
			http.Error(w, "no such run", http.StatusNotFound)
			return
		}
		x, err := bench.Find(sv.benchDir(), ref)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		runs[i] = x
	}
	writeJSON(w, 200, bench.Compare(runs[0], runs[1]))
}

// BenchStatus is GET /v1/bench/status: the run the web started, while it runs, and how the last one ended.
type BenchStatus struct {
	Running bool   `json:"running"`
	Agent   string `json:"agent,omitempty"`
	Model   string `json:"model,omitempty"`
	Started string `json:"started,omitempty"`
	Error   string `json:"error,omitempty"`
	Log     string `json:"log,omitempty"`
}

var (
	argRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:/._@-]*$`)
)

// benchRun is the one bench run the web may start at a time.
type benchRun struct {
	mu  sync.Mutex
	now BenchStatus
}

// start marks a run going and returns it; false when one already is.
func (b *benchRun) start(agent, model string, at time.Time) (BenchStatus, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.now.Running {
		return b.now, false
	}
	b.now = BenchStatus{Running: true, Agent: agent, Model: model, Started: at.UTC().Format(time.RFC3339)}
	return b.now, true
}

// finish marks the run ended with msg ("" when it passed a task).
func (b *benchRun) finish(msg string) {
	b.mu.Lock()
	b.now.Running, b.now.Error = false, msg
	b.mu.Unlock()
}

func (b *benchRun) status() BenchStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.now
}

// benchRuns are the saved runs in one bench dir.
type benchRuns string

func (d benchRuns) log() string { return filepath.Join(string(d), "web-run.log") }

func (d benchRuns) ids() map[string]bool {
	rs, _ := bench.Runs(string(d))
	ids := map[string]bool{}
	for _, r := range rs {
		ids[r.ID] = true
	}
	return ids
}

// outcome is why a finished run has no passing task, "" when it passed any: its exit status,
// no saved result, or a result where every task failed. The web shows it over the log's last lines.
func (d benchRuns) outcome(err error, before map[string]bool) string {
	if err != nil {
		return err.Error()
	}
	rs, _ := bench.Runs(string(d))
	for _, r := range rs {
		if before[r.ID] {
			continue
		}
		if r.Passed == 0 {
			return fmt.Sprintf("no task passed (%d/%d)", r.Passed, r.Total)
		}
		return ""
	}
	return "the run ended with no result saved"
}

// benchExec runs `smithy <args>` with this binary, its output in the bench dir's web-run.log.
func (sv *Server) benchExec(args []string) error {
	if sv.BenchRun != nil {
		return sv.BenchRun(args)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(sv.benchDir(), 0o755); err != nil {
		return err
	}
	f, err := os.Create(benchRuns(sv.benchDir()).log())
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.CommandContext(sv.ctx(), self, args...)
	cmd.Stdout, cmd.Stderr = f, f
	return cmd.Run()
}

// benchStart is POST /v1/bench/run: `smithy bench run --agent <a> [--model <m>]` in the
// background, one at a time; its result lands in the runs list when it ends.
func (sv *Server) benchStart(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Agent string `json:"agent"`
		Model string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || !argRe.MatchString(req.Agent) || (req.Model != "" && !argRe.MatchString(req.Model)) {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"model\":…} with plain names"})
		return
	}
	run, ok := sv.bench.start(req.Agent, req.Model, time.Now())
	if !ok {
		writeJSON(w, 409, map[string]string{"error": "a bench run is already going"})
		return
	}
	args := []string{"bench", "run", "--agent", req.Agent}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	runs := benchRuns(sv.benchDir())
	before := runs.ids()
	done := make(chan struct{})
	sv.Changed(TopicBench, "start "+run.Started)
	go sv.benchWatch(done)
	go func() {
		defer close(done)
		err := sv.benchExec(args)
		msg := runs.outcome(err, before)
		sv.bench.finish(msg)
		sv.Changed(TopicBench, "end "+msg+" "+time.Now().String())
	}()
	writeJSON(w, 202, map[string]string{"status": "started"})
}

// benchWatch pushes the bench topic while a run goes, whenever its log grew (checked every 2 s on
// the daemon, so no page has to poll).
func (sv *Server) benchWatch(done <-chan struct{}) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			if fi, err := os.Stat(benchRuns(sv.benchDir()).log()); err == nil {
				sv.Changed(TopicBench, fi.Size())
			}
		}
	}
}

func (sv *Server) benchStatus(w http.ResponseWriter, r *http.Request) {
	s := sv.bench.status()
	if b, err := os.ReadFile(benchRuns(sv.benchDir()).log()); err == nil {
		if len(b) > 2000 {
			b = b[len(b)-2000:]
		}
		s.Log = string(b)
	}
	writeJSON(w, 200, s)
}
