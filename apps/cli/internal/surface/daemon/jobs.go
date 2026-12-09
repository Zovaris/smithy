package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/proc"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TopicJobs is the live topic carrying each background job's change (an api.Job without its
// lines); "job/<id>" carries that job's output as api.JobOutput.
const TopicJobs = "jobs"

// jobsKept is how many finished jobs the daemon remembers; the oldest go first.
const jobsKept = 50

// DefaultJobAfter is shell.background_after's default.
const DefaultJobAfter = "30s"

// ParseJobAfter reads shell.background_after: a Go duration; "0" or "off" never auto-backgrounds.
func ParseJobAfter(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "0" || strings.EqualFold(s, "off") {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("shell.background_after takes a duration like 30s, or 0/off (got %q)", s)
	}
	return d, nil
}

// jobAfter is how long a `!cmd` runs in place before it moves to the background; 0 never.
func (sv *Server) jobAfter() time.Duration {
	if sv.JobAfter != 0 {
		return max(sv.JobAfter, 0)
	}
	d, err := ParseJobAfter(config.Get("shell.background_after", DefaultJobAfter))
	if err != nil {
		d, _ = ParseJobAfter(DefaultJobAfter)
	}
	return d
}

// JobSpec is what StartJob runs: Cmd with the user's shell in Dir, or Argv when set (an agent's
// command, already wrapped in its sandbox); Env nil inherits the daemon's.
type JobSpec struct {
	Session, Cmd, Dir string
	Argv, Env         []string
	Agent             bool
}

// Job is one running or finished background command.
type Job struct {
	sv     *Server
	out    *shellOut
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	j       api.Job
	bg      bool // the session's shell request stopped waiting: the transcript gets the run
	stopped bool
}

// jobs are the daemon's background jobs. An id carries the daemon's start so a run's id in the
// transcript stays unique across restarts.
type jobs struct {
	mu    sync.Mutex
	n     int
	byID  map[string]*Job
	order []string
}

// ID is the job's id.
func (j *Job) ID() string { return j.j.ID }

// Done is closed once the job ended and its run is in the transcript.
func (j *Job) Done() <-chan struct{} { return j.done }

// View is the job as the API shows it; lines says whether its output comes along.
func (j *Job) View(lines bool) api.Job {
	j.mu.Lock()
	v := j.j
	j.mu.Unlock()
	if lines {
		v.Lines, v.Cut = j.out.view()
	} else {
		v.Lines = nil
	}
	return v
}

// Run is the finished job as a session_shell run; valid after Done.
func (j *Job) Run() ShellRun {
	j.mu.Lock()
	defer j.mu.Unlock()
	return ShellRun{ID: j.j.ID, Cmd: j.j.Cmd, Dir: j.j.Dir, Code: j.j.Code, Err: j.j.Err, TookMS: j.j.TookMS, Lines: j.j.Lines, Cut: j.j.Cut, Bg: j.bg}
}

// Background marks the job as one nobody waits on in place; false when it already ended.
func (j *Job) Background() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.j.State != api.JobRunning {
		return false
	}
	j.bg = true
	return true
}

// Stop kills the job's process tree.
func (j *Job) Stop() {
	j.mu.Lock()
	j.stopped = true
	j.mu.Unlock()
	j.cancel()
}

// StartJob runs spec until it ends or is stopped (no time limit), its output kept like a `!cmd`'s
// and streamed on the live channel. A job with a session lands in that session's transcript as a
// session_shell event when it ends.
func (sv *Server) StartJob(spec JobSpec) *Job {
	ctx, cancel := context.WithCancel(context.Background())
	argv := spec.Argv
	if len(argv) == 0 {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		argv = []string{sh, "-c", spec.Cmd}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = spec.Dir, spec.Env
	cmd.WaitDelay = 2 * time.Second
	proc.Tree(cmd)

	sv.jobs.mu.Lock()
	if sv.jobs.byID == nil {
		sv.jobs.byID = map[string]*Job{}
	}
	sv.jobs.n++
	id := fmt.Sprintf("j%s-%d", strconv.FormatInt(sv.started.Unix()%(36*36*36), 36), sv.jobs.n)
	j := &Job{sv: sv, out: &shellOut{}, cancel: cancel, done: make(chan struct{}),
		j: api.Job{ID: id, Session: spec.Session, Agent: spec.Agent, Cmd: spec.Cmd, Dir: spec.Dir, State: api.JobRunning, Started: time.Now().UnixMilli()}}
	sv.jobs.byID[id] = j
	sv.jobs.order = append(sv.jobs.order, id)
	sv.forgetJobs()
	sv.jobs.mu.Unlock()

	hub, topic := sv.Hub(), "job/"+id
	j.out.onLines = func(ls []ShellLine) { hub.Publish(topic, api.JobOutput{Lines: ls}) }
	hub.Publish(TopicJobs, j.View(false))
	start := time.Now()
	go func() {
		err := j.out.run(cmd)
		lines := j.out.done()
		j.mu.Lock()
		j.j.TookMS, j.j.Lines, j.j.Cut = time.Since(start).Milliseconds(), lines, j.out.cut
		var ee *exec.ExitError
		switch {
		case j.stopped:
			j.j.State, j.j.Code, j.j.Err = api.JobStopped, -1, "stopped"
		case errors.As(err, &ee):
			j.j.Code = ee.ExitCode()
		case err != nil:
			j.j.Code, j.j.Err = -1, text.Clean(err.Error())
		}
		final := j.j.State
		if final == api.JobRunning {
			final = api.JobDone
			if j.j.Code != 0 || j.j.Err != "" {
				final = api.JobFailed
			}
		}
		j.mu.Unlock()
		cancel()
		if spec.Session != "" && !spec.Agent {
			if _, err := sv.Append(KindSessionShell, spec.Session, j.Run()); err != nil && sv.log != nil {
				sv.log("job " + id + ": " + err.Error())
			}
		}
		j.mu.Lock()
		j.j.State = final
		j.mu.Unlock()
		hub.Publish(TopicJobs, j.View(false))
		close(j.done)
	}()
	return j
}

// forgetJobs drops the oldest finished jobs past jobsKept (jobs.mu held).
func (sv *Server) forgetJobs() {
	over := len(sv.jobs.order) - jobsKept
	keep := sv.jobs.order[:0]
	for _, id := range sv.jobs.order {
		j := sv.jobs.byID[id]
		if over > 0 && j.View(false).State != api.JobRunning {
			delete(sv.jobs.byID, id)
			over--
			continue
		}
		keep = append(keep, id)
	}
	sv.jobs.order = keep
}

// Jobs lists the jobs, newest first, without their output.
func (sv *Server) Jobs() []api.Job {
	sv.jobs.mu.Lock()
	all := make([]*Job, 0, len(sv.jobs.order))
	for _, id := range sv.jobs.order {
		all = append(all, sv.jobs.byID[id])
	}
	sv.jobs.mu.Unlock()
	out := make([]api.Job, 0, len(all))
	for _, j := range all {
		out = append(out, j.View(false))
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Started > out[b].Started })
	return out
}

// JobsRunning reports whether any job still runs (the daemon then stays up).
func (sv *Server) JobsRunning() bool {
	for _, j := range sv.Jobs() {
		if j.State == api.JobRunning {
			return true
		}
	}
	return false
}

func (sv *Server) job(id string) *Job {
	sv.jobs.mu.Lock()
	defer sv.jobs.mu.Unlock()
	return sv.jobs.byID[id]
}

// jobSnapshot is the live state of the jobs topic (the list) or of one job's output topic.
func (sv *Server) jobSnapshot(topic string) (any, bool) {
	if topic == TopicJobs {
		return sv.Jobs(), true
	}
	if id, ok := strings.CutPrefix(topic, "job/"); ok {
		if j := sv.job(id); j != nil {
			lines, _ := j.out.view()
			return api.JobOutput{Lines: lines}, true
		}
	}
	return nil, false
}

// StopJobs kills every running job (daemon shutdown).
func (sv *Server) StopJobs() {
	sv.jobs.mu.Lock()
	defer sv.jobs.mu.Unlock()
	for _, j := range sv.jobs.byID {
		j.cancel()
	}
}

// listJobs is GET /v1/jobs.
func (sv *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, sv.Jobs())
}

// getJob is GET /v1/jobs/{id}: the job with its output.
func (sv *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j := sv.job(r.PathValue("id"))
	if j == nil {
		writeJSON(w, 404, map[string]string{"error": "no such job"})
		return
	}
	writeJSON(w, 200, j.View(true))
}

// stopJob is POST /v1/jobs/{id}/stop.
func (sv *Server) stopJob(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) {
		return
	}
	j := sv.job(r.PathValue("id"))
	if j == nil {
		writeJSON(w, 404, map[string]string{"error": "no such job"})
		return
	}
	j.Stop()
	writeJSON(w, 200, j.View(false))
}
