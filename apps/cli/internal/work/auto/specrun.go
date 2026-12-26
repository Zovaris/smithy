package auto

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Specer is a Source whose issues can hold a spec.
type Specer interface {
	Source
	// Read returns the issue with this key as it stands now.
	Read(key string) (Issue, error)
	// Write gives was, as Read returned it, a new body and, when status is not empty, that status, in
	// one change. It writes nothing and returns ErrChanged when the issue is no longer as in was, and
	// ErrNoStatus when there is no such status.
	Write(was Issue, body, status string) error
}

var (
	// ErrChanged: the issue changed since it was read.
	ErrChanged = errors.New("the issue changed meanwhile")
	// ErrNoStatus: the tracker has no status of that name.
	ErrNoStatus = errors.New("no such status")
)

const (
	specTimeout = 20 * time.Minute
	// maxSpecTries is how many agent runs one spec gets, a run cut by a crash included.
	maxSpecTries = 2
	// specPatience is how long a spec waits on a tracker that fails before it is given up.
	specPatience = 24 * time.Hour
	// maxSpecOutput is how much of the end of the agent's output is kept.
	maxSpecOutput = 1 << 20
)

// tail keeps the last n bytes written to it.
type tail struct {
	b []byte
	n int
}

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2*t.n {
		t.b = append([]byte(nil), t.b[len(t.b)-t.n:]...)
	}
	return len(p), nil
}

func (t *tail) String() string { return string(t.b[max(0, len(t.b)-t.n):]) }

// specAgent runs prompt with a read-only smithy agent in serve's directory and returns its output.
// --profile auto puts it under auto.sandbox, as every unattended worker.
func (sv *Server) specAgent(ctx context.Context, agent, prompt string) (string, error) {
	exe, err := sv.exe()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "smithy-spec-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(file, []byte(prompt), 0o600); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, specTimeout+time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "agent", "--readonly", "--profile", "auto", "--timeout", strconv.Itoa(int(specTimeout.Minutes())), "--cwd", sv.Opt.Cwd, file)
	cmd.Dir, cmd.Env = sv.Opt.Cwd, agents.Scrub(os.Environ())
	if agent != "custom" {
		cmd.Env = append(cmd.Env, "AGENT_CLI="+agent)
	}
	// smithy agent passes a TERM on to its agent, which runs in its own process group
	cmd.Cancel = func() error {
		if cmd.Process.Signal(syscall.SIGTERM) != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 10 * time.Second
	out, errOut := tail{n: maxSpecOutput}, tail{n: 4 << 10}
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", RunError(err, errOut.String(), out.String())
	}
	return out.String(), nil
}

// RunError is why a `smithy agent` run ended in err, on one line without secrets. The agent's own
// output, its errors included, comes on stdout, so without a stderr the last line of that says why.
func RunError(err error, stderr, stdout string) error {
	why := stderr
	if strings.TrimSpace(why) == "" {
		why = strings.TrimSpace(stdout)
		why = why[strings.LastIndex(why, "\n")+1:]
	}
	if why = text.Cut(Clean(proof.Redact(why)), 300); why == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, why)
}

// ReadOnlyAgent refuses an agent with no read-only mode, which can't be trusted with a tracker's or a
// chat's text.
func ReadOnlyAgent(agent string) error {
	if k := agents.Kind(agent); k == "cursor" || k == "freehand" {
		return fmt.Errorf("%s has no read-only mode: set auto.agent to another agent", k)
	}
	return nil
}

// specAgentReady refuses an agent ReadOnlyAgent does, or one auto.sandbox can't hold.
func (sv *Server) specAgentReady(agent string) error {
	if err := ReadOnlyAgent(agent); err != nil {
		return err
	}
	return sv.sandboxReady(agent)
}

// startSpec works on the oldest issue in the spec step, one at a time, beside the loop: a run takes
// minutes, and an orchestrator building other issues does not hold it back. held says whether a cost
// cap or a limited pool keeps new agents from starting.
func (sv *Server) startSpec(s Settings, srcs []Source, held func() bool) {
	if len(s.SpecStatuses) == 0 || sv.specBusy.Load() {
		return
	}
	st, err := Load()
	if err != nil {
		sv.logf("serve: spec: %v", err)
		return
	}
	todo := st.ActiveSpecs()
	slices.SortStableFunc(todo, func(a, b SpecIssue) int { return a.Failed.Compare(b.Failed) })
	for _, sp := range todo {
		var src Specer
		for _, x := range srcs {
			if y, ok := x.(Specer); ok && x.Name() == sp.Source {
				src = y
			}
		}
		if src == nil || st.running(sp.Source, sp.Key) {
			continue // its source is off, or its build still runs
		}
		if sp.Stage != specWriting {
			if held() {
				return
			}
			if err := sv.specAgentReady(sv.hb.Agent); err != nil {
				sv.logf("serve: no spec for %s: %v", sp.ID, err)
				return
			}
		}
		ctx := sv.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		r := &specRun{sv: sv, s: s, src: src, sp: *st.Specs[sp.ref()], agent: sv.hb.Agent}
		sv.specBusy.Store(true)
		sv.specs.Add(1)
		go func() {
			defer sv.specs.Done()
			defer sv.specBusy.Store(false)
			r.do(ctx)
		}()
		return
	}
}

// specRun takes one issue through the spec step. Every step is in the state before it happens, so a
// crash resumes: a run cut short starts again, and a spec that may be in the issue already is looked
// for by its stamp, never written twice.
type specRun struct {
	sv    *Server
	s     Settings
	src   Specer
	sp    SpecIssue
	agent string
	url   string // the issue's web link, when Read gives one better than the poll's
}

// keep changes the issue's entry in the state.
func (r *specRun) keep(f func(st *State, sp *SpecIssue)) bool {
	err := update(func(st *State) error {
		if sp := st.Specs[r.sp.ref()]; sp != nil {
			f(st, sp)
			r.sp = *sp
		}
		return nil
	})
	if err != nil {
		r.sv.logf("serve: spec %s: state: %v", r.sp.ID, err)
	}
	return err == nil
}

// end closes the run: its approval to write a spec is used up. status is where the issue is now.
func (r *specRun) end(status, kind, detail string) {
	r.keep(func(_ *State, sp *SpecIssue) {
		sp.Stage, sp.Text, sp.Stamp, sp.Tries, sp.Ended, sp.Status, sp.Left = "", "", "", 0, now(), status, ""
		if !r.s.InSpec(status) {
			sp.Left = status
		}
	})
	r.sv.logf("spec %s %s: %s", r.sp.Source, r.sp.ID, detail)
	if kind != "" {
		_ = events.Append(events.Event{Kind: kind, Source: r.sp.Source, ID: r.sp.ID, PR: cmp.Or(r.url, r.sp.URL), Detail: detail})
	}
}

// later leaves the issue as it is for the next cycle, unless its tracker has failed for too long.
func (r *specRun) later(err error) {
	if now().Sub(r.sp.Since) > specPatience {
		r.end(r.sp.Status, "spec_failed", "given up: "+err.Error())
		return
	}
	r.keep(func(_ *State, sp *SpecIssue) { sp.Failed = now() })
	r.sv.logf("serve: spec %s: %v; it is tried again", r.sp.ID, err)
}

// read is the issue as it stands now; the board knows a synced issue's web link only from here.
func (r *specRun) read() (Issue, error) {
	i, err := r.src.Read(r.sp.Key)
	r.url = i.URL
	return i, err
}

// moved ends the run when the issue is no longer in a status that asks for a spec.
func (r *specRun) moved(i Issue) bool {
	if r.s.InSpec(i.Status) {
		return false
	}
	r.end(i.Status, "", "no spec needed, a person moved it to "+dash(i.Status))
	return true
}

func (r *specRun) do(ctx context.Context) {
	if r.sp.Stage != specWriting && !r.draft(ctx) {
		return
	}
	r.write()
}

// draft runs the agent and keeps what it wrote; false when there is nothing to put in the issue.
func (r *specRun) draft(ctx context.Context) bool {
	i, err := r.read()
	if err != nil {
		r.later(err)
		return false
	}
	if r.moved(i) {
		return false
	}
	if r.sp.Tries >= maxSpecTries {
		r.end(i.Status, "spec_failed", fmt.Sprintf("given up after %d runs; move it out and back to try again", r.sp.Tries))
		return false
	}
	if rest, _ := SetSpec(i.Body, ""); len(rest) > MaxBody-maxSpec-1<<10 {
		r.end(i.Status, "spec_failed", "its text is too long to add a spec to")
		return false
	}
	why := ""
	if !r.keep(func(st *State, sp *SpecIssue) {
		// again under the lock: the loop may have launched issues since this run was picked
		if s := r.s; s.MaxPerDay > 0 && st.Started(now()) >= s.MaxPerDay {
			why = fmt.Sprintf("daily cap %d reached", s.MaxPerDay)
			return
		}
		st.unqueueSpecs(r.s)
		if st.SpecRuns == nil {
			st.SpecRuns = map[string]int{}
		}
		st.SpecRuns[day(now())]++
		sp.Stage = specRunning
		sp.Tries++
	}) {
		return false
	}
	if why != "" {
		r.sv.logf("spec none: %s (%s waits)", why, r.sp.ID)
		r.sv.capReached(why)
		return false
	}
	r.sv.logf("spec %s %s: started, read-only %s", r.sp.Source, r.sp.ID, r.agent)
	_ = events.Append(events.Event{Kind: "spec_started", Source: r.sp.Source, ID: r.sp.ID, PR: r.sp.URL, Detail: r.sp.Title})
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	nonce := hex.EncodeToString(b)
	out, err := r.sv.runSpecAgent(ctx, r.agent, SpecPrompt(i, nonce))
	spec := ""
	if err == nil {
		spec, err = ParseSpec(out, nonce)
	}
	if err != nil {
		stopped := ctx.Err() != nil
		r.keep(func(_ *State, sp *SpecIssue) {
			sp.Stage = specWaiting
			if stopped {
				sp.Tries-- // serve stopped, the agent did not fail
			}
		})
		if !stopped && r.sp.Tries >= maxSpecTries {
			r.end(i.Status, "spec_failed", fmt.Sprintf("given up after %d runs: %v", r.sp.Tries, err))
			return false
		}
		r.sv.logf("serve: spec %s: %v; it waits for another run", r.sp.ID, err)
		return false
	}
	return r.keep(func(_ *State, sp *SpecIssue) {
		sp.Stamp = specStamp(now(), nonce)
		sp.Stage, sp.Text = specWriting, specSection(spec, sp.Stamp)
	})
}

// write puts the spec in the issue and moves it to auto.spec_review_status, in one change, on the
// text as it stands at that moment.
func (r *specRun) write() {
	to := r.s.SpecReview
	if r.s.Approved(to) || r.s.InSpec(to) {
		to = "" // LoadSettings refuses this; smithy never approves
	}
	for try := 0; ; try++ {
		i, err := r.read()
		if err != nil {
			r.later(err)
			return
		}
		if from, end, _ := findSpec(i.Body); from >= 0 && r.sp.Stamp != "" && strings.Contains(i.Body[from:end], r.sp.Stamp) {
			r.end(i.Status, "spec_written", "spec already in the issue")
			return
		}
		if r.moved(i) {
			return
		}
		body, stray := SetSpec(i.Body, r.sp.Text)
		if len(body) > MaxBody {
			r.end(i.Status, "spec_failed", "its text is too long to add a spec to")
			return
		}
		err = r.src.Write(i, body, to)
		switch {
		case err == nil:
			where := i.Status
			if to != "" {
				where = to
			}
			detail := "spec written, now in " + where
			if stray {
				detail += "; other spec markers in the text were left as they are"
			}
			r.end(where, "spec_written", detail)
			return
		case errors.Is(err, ErrNoStatus) && to != "":
			r.sv.logf("serve: spec %s: %v; it stays in %s (fix auto.spec_review_status)", r.sp.ID, err, i.Status)
			to = ""
		case errors.Is(err, ErrChanged) && try < 5:
		default:
			r.later(err)
			return
		}
	}
}
