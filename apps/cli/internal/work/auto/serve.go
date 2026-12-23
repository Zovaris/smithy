package auto

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/sandbox"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

// ServeUsage is the text for `smithy auto serve --help`.
const ServeUsage = `usage: smithy auto serve [--agent <cli>] [--once] [--max-hours <n>]
Turns auto mode on (auto.enabled, as smithy auto on) and runs the auto loop in the foreground with no
tokens and no harness (it starts smithy daemon, which runs this loop, or attaches to it): polls auto.sources every auto.every seconds and,
when auto take yields a task dir, starts one headless orchestrator session (smithy agent --bg
--profile auto) that runs tend auto once on it. At most one orchestrator at a time; new issues stay
queued until it ends. Outside a git checkout the github source is skipped. Its output goes to ~/.smithy/auto/sessions/<time>.log.
  --agent      agent CLI for the orchestrator (default: auto.agent, else the detected one)
  --once       one cycle, then exit (a started orchestrator keeps running)
  --max-hours  exit after this many hours (default: no limit)
In a terminal it shows a live status view (Esc, q or Ctrl+C asks to stop); otherwise one line per
event. Stopping serve never stops the orchestrator or its workers. Heartbeat: ~/.smithy/auto/serve.json.`

// Heartbeat is ~/.smithy/auto/serve.json, rewritten by smithy auto serve every cycle.
type Heartbeat struct {
	PID        int       `json:"pid"`
	Started    time.Time `json:"started"`
	Agent      string    `json:"agent"`
	Every      int       `json:"every"`
	LastCycle  time.Time `json:"last_cycle"`
	State      string    `json:"state"` // off, idle, polling or orchestrating
	SessionLog string    `json:"session_log,omitempty"`
	SessionPID int       `json:"session_pid,omitempty"`
	PIDStart   string    `json:"pid_start,omitempty"`     // the process's start time, so a reused pid reads as dead
	SessionPS  string    `json:"session_start,omitempty"` // same, for the orchestrator
	SessionAt  time.Time `json:"session_at,omitzero"`
	SessionDir string    `json:"session_dir,omitempty"`
}

// ServeFile is the heartbeat's path.
func ServeFile() string { return filepath.Join(layout.Home(), "auto", "serve.json") }

// SessionsDir holds each orchestrator's prompt and log.
func SessionsDir() string { return filepath.Join(layout.Home(), "auto", "sessions") }

// ReadServe reads the heartbeat; nil when serve is not running.
func ReadServe() (*Heartbeat, error) {
	b, err := os.ReadFile(ServeFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hb Heartbeat
	if err := json.Unmarshal(b, &hb); err != nil {
		return nil, fmt.Errorf("%s: %w", ServeFile(), err)
	}
	return &hb, nil
}

// Health is "running", "stale" (its process is gone, or no cycle within 3x auto.every) or
// "not running" (no heartbeat).
func (hb *Heartbeat) Health(now time.Time) string {
	if hb == nil {
		return "not running"
	}
	last := hb.LastCycle
	if last.IsZero() {
		last = hb.Started
	}
	every := max(hb.Every, 1)
	if !AliveAs(hb.PID, hb.PIDStart) || now.Sub(last) > time.Duration(3*every)*time.Second {
		return "stale"
	}
	return "running"
}

// SessionRunning reports whether the heartbeat's orchestrator process is still alive.
func (hb *Heartbeat) SessionRunning() bool {
	return hb != nil && hb.SessionPID > 0 && AliveAs(hb.SessionPID, hb.SessionPS)
}

// ticksPrefix marks a start that is counted from the boot, not told as a time.
const ticksPrefix = "boot:"

// procStart tells when pid started ("" when unknown, as on Windows). On Linux that is counted from
// the boot: the time ps gives moves whenever the clock is corrected, as in Docker on a Mac.
var procStart = func(pid int) string {
	if runtime.GOOS == "windows" || pid <= 0 {
		return ""
	}
	if s := bootStart("/proc", pid); s != "" {
		return s
	}
	return psStart(pid)
}

// bootStart is "boot:<boot id>:<ticks>" for pid from the Linux process files in dir, "" elsewhere.
func bootStart(dir string, pid int) string {
	stat, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(pid), "stat"))
	if err != nil {
		return ""
	}
	// The name in parentheses may hold anything, so the fields are counted after its end.
	f := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(f) < 20 {
		return ""
	}
	boot, _ := os.ReadFile(filepath.Join(dir, "sys/kernel/random/boot_id"))
	return ticksPrefix + strings.TrimSpace(string(boot)) + ":" + f[19]
}

func psStart(pid int) string {
	out, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(string(out)), " ")
}

// ProcStart tells when pid started, to know it again ("" when unknown).
func ProcStart(pid int) string { return procStart(pid) }

// AliveAs reports whether pid is alive and, when start is known, is still the process that
// started then (a reused pid reads as dead).
func AliveAs(pid int, start string) bool {
	if !Alive(pid) {
		return false
	}
	if start == "" {
		return true
	}
	now := procStart(pid)
	if strings.HasPrefix(now, ticksPrefix) && !strings.HasPrefix(start, ticksPrefix) {
		now = psStart(pid) // written before v0.33
	}
	return now == "" || now == start
}

// Alive reports whether a process with this pid exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// ServeOptions are the flags of one serve run.
type ServeOptions struct {
	Agent    string
	Once     bool
	MaxHours float64
	Cwd      string
}

// DefaultAgent is auto.agent, else the CLI smithy agent would pick ("" when none). An
// api:<provider>/<model> agent spends the user's key, so it counts only from the user settings.
func DefaultAgent() string {
	if a := config.Get("auto.agent", ""); a != "" && !strings.HasPrefix(a, "api:") {
		return a
	}
	if u, _ := config.UserGet("auto.agent", ""); strings.HasPrefix(u, "api:") {
		return u
	}
	return agents.ResolveCLI(os.Getenv, func(b string) bool { _, err := exec.LookPath(b); return err == nil })
}

// SessionHours is auto.session_hours: how long one orchestrator may run before smithy agent ends it.
func SessionHours() float64 {
	f, err := strconv.ParseFloat(config.Get("auto.session_hours", "3"), 64)
	if err != nil || f <= 0 {
		return 3
	}
	return f
}

// Prompt is the orchestrator's fixed prompt for one task dir.
func Prompt(dir string, hours float64) string {
	tend := "the tend skill's SKILL.md"
	if p, ok := skills.FindSkill("tend"); ok {
		tend = p
	}
	return fmt.Sprintf(`Read %s and follow it for `+"`tend auto once %s`"+`: start warden on that dir (its batch values are pre-answered; this run is the user's yes), launching workers with `+"`smithy agent`"+` (separate processes that outlive you). Report each issue with `+"`smithy auto report`"+` as its card moves. End when every item is ready, merged or blocked, or after %s hours; then print one line per issue and done:.
`, tend, dir, strconv.FormatFloat(hours, 'g', -1, 64))
}

// Server is one smithy auto serve run. Log gets one line per event.
type Server struct {
	Opt    ServeOptions
	Log    func(string)
	logMu  sync.Mutex // an abandoned cycle and stopped() may log at the same time
	beatMu sync.Mutex // guards ended: an abandoned cycle must not rewrite the heartbeat after Run removed it
	ended  bool
	hb     Heartbeat
	mkdr   func(string) (string, error)
	note   *notify.Notifier
	// flushes counts notification flushes a cycle started; Run waits for them before it returns.
	flushes sync.WaitGroup
	capMu   sync.Mutex
	capDay  string // local day a cap_reached event was last recorded (issue cap or spend cap)
	// limitedAt is the reset time a "limited" event was last recorded for (smithy pool).
	limitedAt time.Time
	// cycles counts cycle goroutines, including one Run stopped waiting for.
	cycles sync.WaitGroup
	// exe is the smithy binary launch runs.
	exe func() (string, error)
	// sandboxReady fails closed before an orchestrator starts when auto.sandbox can't sandbox
	// the workers it would launch with an agent.
	sandboxReady func(agent string) error
	// grace is how long Run waits for a cycle still in flight when it stops; capWait is how much
	// longer it waits after grace for a cycle that is still running.
	grace, capWait time.Duration
	// ctx ends with Run and stops the spec agent; specs counts its goroutine, specBusy says one runs.
	ctx      context.Context
	specs    sync.WaitGroup
	specBusy atomic.Bool
	// runSpecAgent runs the spec agent on a prompt and returns its output.
	runSpecAgent func(ctx context.Context, agent, prompt string) (string, error)
	// prOutcome reads a pull request's state and review; openPR opens the one of an idea branch.
	prOutcome func(pr string) (state, review string, err error)
	openPR    func(i *Idea, n int) (string, error)
	// runShow, pullHead, mergeBlock and merge show a pull request and merge it; showBusy says one is shown.
	runShow    func(ctx context.Context, p pull, head string) (string, []string, bool, error)
	pullHead   func(pr string) (state, head string, err error)
	mergeBlock func(pr, dir string) string
	merge      func(pr string) error
	showBusy   atomic.Bool
	toldDir    string // the last task dir tellUnmerged looked at
}

// NewServer checks no other serve is running and writes the first heartbeat.
func NewServer(o ServeOptions, log func(string)) (*Server, error) {
	if o.Agent == "" {
		o.Agent = DefaultAgent()
	}
	// Without an agent the daemon still starts (chat, the API and the app need it, not the
	// autonomous loop): Cycle waits for one. A one-off run has no loop to wait in, so it fails.
	if o.Agent == "" && o.Once {
		return nil, agents.ErrNoCLI
	}
	if o.Cwd == "" {
		o.Cwd, _ = os.Getwd()
	}
	err := acquire(ServeFile(), func(b []byte) bool {
		var prev Heartbeat
		return json.Unmarshal(b, &prev) == nil && prev.PID != os.Getpid() && AliveAs(prev.PID, prev.PIDStart)
	})
	if errors.Is(err, errHeld) {
		prev, _ := ReadServe()
		pid := 0
		if prev != nil {
			pid = prev.PID
		}
		return nil, fmt.Errorf("serve already running (pid %d); stop it first", pid)
	}
	if err != nil {
		return nil, err
	}
	s, _ := LoadSettings()
	sv := &Server{Opt: o, Log: log, mkdr: taskDir, note: notify.New(log),
		exe: os.Executable, sandboxReady: sandboxReadyFor, grace: 30 * time.Second, capWait: 2 * time.Minute,
		hb: Heartbeat{PID: os.Getpid(), PIDStart: procStart(os.Getpid()), Started: now(), Agent: o.Agent, Every: s.Every, State: "idle"}}
	sv.runSpecAgent, sv.prOutcome, sv.openPR = sv.specAgent, prOutcome, sv.openIdeaPR
	sv.runShow, sv.pullHead, sv.mergeBlock, sv.merge = sv.showAgent, pullHead, gitx.MergeBlock, mergePR
	sv.adopt()
	return sv, sv.beat()
}

// Session is ~/.smithy/auto/orchestrator.json, the lock that keeps one orchestrator at a time; it
// outlives serve, so a restarted serve never starts a second one.
type Session struct {
	PID   int       `json:"pid"`
	Log   string    `json:"log"`
	Dir   string    `json:"dir"`
	At    time.Time `json:"at"`
	Start string    `json:"start,omitempty"`
}

var errHeld = errors.New("held")

// acquire creates path exclusively (O_EXCL). When it exists, held decides from its content
// whether its owner is alive: errHeld if so, else the stale file is replaced once.
func acquire(path string, held func([]byte) bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	for try := 0; ; try++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = f.WriteString("{}\n")
			return f.Close()
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		b, _ := os.ReadFile(path)
		if len(strings.TrimSpace(string(b))) > 2 && held(b) || try > 0 {
			return errHeld
		}
		os.Remove(path)
	}
}

// LockFile is the orchestrator lock's path.
func LockFile() string { return filepath.Join(layout.Home(), "auto", "orchestrator.json") }

// ReadLock reads the orchestrator lock; nil when there is none.
func ReadLock() *Session {
	b, err := os.ReadFile(LockFile())
	if err != nil {
		return nil
	}
	var s Session
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

// adopt copies a recorded orchestrator into the heartbeat.
func (sv *Server) adopt() {
	if l := ReadLock(); l != nil {
		sv.hb.SessionPID, sv.hb.SessionLog, sv.hb.SessionDir, sv.hb.SessionAt, sv.hb.SessionPS = l.PID, l.Log, l.Dir, l.At, l.Start
	}
}

func (sv *Server) release() {
	sv.beatMu.Lock()
	sv.ended = true
	os.Remove(ServeFile())
	sv.beatMu.Unlock()
}

// Heartbeat is the current heartbeat.
func (sv *Server) Heartbeat() Heartbeat { return sv.hb }

func (sv *Server) beat() error {
	sv.beatMu.Lock()
	defer sv.beatMu.Unlock()
	if sv.ended {
		return nil
	}
	b, _ := json.MarshalIndent(sv.hb, "", "  ")
	f := ServeFile()
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	return fsx.WriteAtomic(f, append(b, '\n'), 0o600)
}

func (sv *Server) logf(format string, a ...any) {
	if sv.Log != nil {
		sv.logMu.Lock()
		defer sv.logMu.Unlock()
		sv.Log(Clean(fmt.Sprintf(format, a...)))
	}
}

// Run loops until ctx ends, --once's cycle is done or --max-hours passes, then removes the
// heartbeat. A running orchestrator is left alone.
func (sv *Server) Run(ctx context.Context) error {
	defer sv.flushes.Wait()
	ctx, cancel := context.WithCancel(ctx)
	sv.ctx = ctx
	defer func() { cancel(); sv.specs.Wait() }()
	defer func() {
		sv.beatMu.Lock()
		sv.ended = true
		os.Remove(ServeFile())
		sv.beatMu.Unlock()
	}()
	var deadline <-chan time.Time
	if sv.Opt.MaxHours > 0 {
		t := time.NewTimer(time.Duration(sv.Opt.MaxHours * float64(time.Hour)))
		defer t.Stop()
		deadline = t.C
	}
	sv.logf("serve started: pid %d, agent %s", sv.hb.PID, sv.hb.Agent)
	for {
		res := make(chan time.Duration, 1)
		sv.cycles.Add(1)
		go func() { defer sv.cycles.Done(); res <- sv.Cycle() }()
		var every time.Duration
		select {
		case every = <-res:
		case <-ctx.Done():
			sv.finishCycle(res)
			sv.stopped()
			return nil
		case <-deadline:
			sv.logf("serve: --max-hours reached")
			sv.finishCycle(res)
			sv.stopped()
			return nil
		}
		if sv.Opt.Once {
			sv.waitSpec(ctx, deadline)
			sv.logf("serve: --once done")
			return nil
		}
		select {
		case <-ctx.Done():
			sv.stopped()
			return nil
		case <-deadline:
			sv.logf("serve: --max-hours reached")
			sv.stopped()
			return nil
		case <-time.After(every):
		}
	}
}

// waitSpec waits for a spec the --once cycle started.
func (sv *Server) waitSpec(ctx context.Context, deadline <-chan time.Time) {
	done := make(chan struct{})
	go func() { sv.specs.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	case <-deadline:
	}
}

// finishCycle waits for the cycle in flight so Run never returns while it still reads settings
// or sources. A cycle still running after sv.grace is logged and waited for up to sv.capWait
// more; past that Run stops anyway and says so, rather than hang.
func (sv *Server) finishCycle(res <-chan time.Duration) {
	select {
	case <-res:
		return
	case <-time.After(sv.grace):
		sv.logf("serve: a cycle was still running %s after stop; waiting up to %s more", sv.grace, sv.capWait)
	}
	select {
	case <-res:
	case <-time.After(sv.capWait):
		sv.logf("serve: a cycle was still running %s after stop; stopping without it", sv.grace+sv.capWait)
	}
}

func (sv *Server) stopped() {
	msg := "serve stopped"
	if sv.hb.SessionRunning() {
		msg += fmt.Sprintf("; orchestrator pid %d keeps running (log %s; smithy stats or smithy cards board shows its workers)", sv.hb.SessionPID, sv.hb.SessionLog)
	}
	sv.logf("%s", msg)
	_ = events.Append(events.Event{Kind: "serve_down", Detail: "serve stopped"})
	if sv.note != nil {
		sv.note.Final(now())
	}
}

// Cycle polls once and, when no orchestrator is running, takes the queue into a task dir and
// starts one. It returns the wait before the next cycle.
func (sv *Server) Cycle() time.Duration {
	s, err := LoadSettings()
	if err != nil {
		sv.logf("serve: settings: %v", err)
		sv.hb.LastCycle, sv.hb.State = now(), "idle"
		_ = sv.beat()
		return 60 * time.Second
	}
	if !Enabled() {
		sv.hb.Every, sv.hb.State, sv.hb.LastCycle = s.Every, "off", now()
		_ = sv.beat()
		return time.Duration(s.Every) * time.Second
	}
	// No agent yet: look again each cycle, so installing one needs no restart. Logged once.
	if sv.hb.Agent == "" {
		sv.hb.Agent = DefaultAgent()
		if sv.hb.Agent == "" {
			if sv.hb.State != "no agent" {
				sv.logf("serve: no agent CLI found; install one (or set auto.agent), the loop waits for it")
			}
			sv.hb.Every, sv.hb.State, sv.hb.LastCycle = s.Every, "no agent", now()
			_ = sv.beat()
			return time.Duration(s.Every) * time.Second
		}
		sv.logf("serve: agent %s found", sv.hb.Agent)
	}
	sv.hb.Every, sv.hb.State = s.Every, "polling"
	_ = sv.beat()
	if ghx.RepoRoot(sv.Opt.Cwd) == "" {
		s.Sources = slices.DeleteFunc(slices.Clone(s.Sources), func(n string) bool { return n == "github" })
	}
	srcs, openErr := s.Open("")
	if openErr != nil {
		sv.logf("serve: %v", openErr)
	}
	if !sv.hb.SessionRunning() {
		sv.keepUnsaid()
	}
	if len(srcs) > 0 {
		sv.sendReports(srcs)
		got, err := Poll(s, srcs, logWriter{sv})
		for _, q := range got {
			sv.logf("%s", q.Line())
		}
		if err != nil {
			sv.logf("serve: poll: %v", err)
		}
	}
	sv.recordOutcomes()
	sv.hb.LastCycle = now()
	sv.adopt()
	sv.ideaWork(sv.hb.SessionRunning())
	held := sync.OnceValue(func() bool { return sv.overCap(s) || sv.poolHeld() })
	if open, _ := InHours(s.Hours, now()); open && !s.Paused {
		sv.startSpec(s, srcs, held)
		sv.showWork(held)
	}
	switch {
	case sv.hb.SessionRunning():
		sv.hb.State = "orchestrating"
	case s.Paused:
		sv.hb.State = "idle"
		sv.logf("serve: paused (auto.paused); nothing launches")
	default:
		sv.hb.State = "idle"
		if sv.hb.SessionPID > 0 {
			sv.logf("orchestrator pid %d ended (log %s)", sv.hb.SessionPID, sv.hb.SessionLog)
			n, gaveUp, err := Requeue(sv.hb.SessionDir)
			switch {
			case err != nil:
				sv.logf("serve: requeue: %v", err)
			case n > 0:
				sv.logf("requeued %d issue(s): orchestrator started nothing (log %s)", n, sv.hb.SessionLog)
			}
			for _, id := range gaveUp {
				sv.logf("giving up on %s: orchestrators started nothing %d times; it stays launched", id, MaxRequeues+1)
				_ = events.Append(events.Event{Kind: "orchestrator_failed", ID: id, Detail: "orchestrators started nothing; gave up"})
			}
			sv.tellUnmerged(sv.hb.SessionDir)
			sv.hb.SessionPID, sv.hb.SessionDir = 0, ""
		}
		if held() {
			break
		}
		if err := acquire(LockFile(), func(b []byte) bool {
			var l Session
			return json.Unmarshal(b, &l) == nil && AliveAs(l.PID, l.Start)
		}); err != nil {
			sv.logf("serve: orchestrator lock: %v", err)
			break
		}
		before, _ := os.ReadFile(StateFile())
		r, err := Take(s, 0, sv.mkdr)
		switch {
		case err != nil:
			os.Remove(LockFile())
			sv.logf("serve: take: %v", err)
		case r.Count == 0:
			os.Remove(LockFile())
			if r.Why != "empty queue" {
				sv.logf("auto none: %s", r.Why)
			}
			if strings.HasPrefix(r.Why, "daily cap") {
				sv.capReached(r.Why)
			}
		default:
			var err error
			if r.Branch != "" {
				err = startBranch(sv.Opt.Cwd, r.Branch, branchFrom(r.Branch))
			}
			if err == nil {
				err = sv.launch(r.Dir)
			}
			if err != nil {
				os.Remove(LockFile())
				if before != nil {
					if err := untake(before); err != nil {
						sv.logf("serve: queue not put back: %v", err)
					}
				}
				os.RemoveAll(r.Dir)
				sv.logf("serve: orchestrator did not start, %d issue(s) back in the queue: %v", r.Count, err)
				_ = events.Append(events.Event{Kind: "orchestrator_failed", Detail: fmt.Sprintf("did not start, %d issue(s) back in the queue", r.Count)})
			} else {
				sv.hb.State = "orchestrating"
				sv.logf("orchestrator started: pid %d, %d issue(s), %s, log %s", sv.hb.SessionPID, r.Count, r.Dir, sv.hb.SessionLog)
			}
		}
	}
	_ = sv.beat()
	sv.beatMu.Lock()
	ended := sv.ended
	if sv.note != nil && !ended {
		sv.flushes.Add(1)
		go func() { defer sv.flushes.Done(); sv.note.Flush(now()) }()
	}
	sv.beatMu.Unlock()
	return time.Duration(s.Every) * time.Second
}

// recordOutcomes appends an "outcome" event for each auto PR merged, closed or sent back with
// changes requested since the last cycle, over the last 30 days of events. An issue whose pull request
// is merged is reported completed.
func (sv *Server) recordOutcomes() {
	es, err := events.Read(now().AddDate(0, 0, -30), 0)
	if err != nil {
		sv.logf("serve: outcomes: %v", err)
		return
	}
	for _, e := range Outcomes(es, sv.prOutcome) {
		sv.logf("outcome %s/%s %s %s", e.Batch, e.Item, e.Detail, e.PR)
		if e.Detail == "merged" {
			if err := update(func(st *State) error { st.merged(e); return nil }); err != nil {
				sv.logf("serve: outcomes: %v", err)
				continue // seen again next cycle
			}
		}
		_ = events.Append(e)
	}
}

// overCap reports whether today's reported spend is at or over auto.max_cost_per_day; it logs
// each time and records one cap_reached event per day.
func (sv *Server) overCap(s Settings) bool {
	if s.MaxCostPerDay == nil {
		return false
	}
	t := now()
	es, err := events.Read(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()), 0)
	if err != nil {
		sv.logf("serve: spend: %v", err)
	}
	spent := events.Spend(es, t, 1)[0]
	if spent < *s.MaxCostPerDay {
		return false
	}
	msg := fmt.Sprintf("daily spend cap %s reached (%s today)", usage.Cost(s.MaxCostPerDay), usage.Cost(&spent))
	sv.logf("serve: %s; nothing launches until tomorrow", msg)
	sv.capReached(msg)
	return true
}

// capReached records one cap_reached event per local day.
func (sv *Server) capReached(why string) {
	sv.capMu.Lock()
	defer sv.capMu.Unlock()
	if d := day(now()); sv.capDay != d {
		sv.capDay = d
		_ = events.Append(events.Event{Kind: "cap_reached", Detail: why})
	}
}

// untake puts back the state before a take whose orchestrator did not start, keeping what a spec run
// recorded meanwhile.
func untake(before []byte) error {
	return update(func(st *State) error {
		var old State
		if err := json.Unmarshal(before, &old); err != nil {
			return err
		}
		old.Specs, old.SpecRuns, old.Ideas, old.Reports = st.Specs, st.SpecRuns, st.Ideas, st.Reports
		*st = old
		return nil
	})
}

// poolHeld reports whether every pool account serve's agent could use is limited; it logs the
// earliest reset each time and records one "limited" event per reset time.
func (sv *Server) poolHeld() bool {
	h := agents.PoolHarness(sv.hb.Agent)
	if h == "" {
		return false
	}
	until, all := pool.Earliest(h, now())
	if !all {
		return false
	}
	msg := "every pool account is limited; earliest reset " + until.Local().Format("2006-01-02 15:04")
	sv.logf("serve: %s; nothing launches until then", msg)
	if !sv.limitedAt.Equal(until) {
		sv.limitedAt = until
		_ = events.Append(events.Event{Kind: "limited", Detail: msg})
	}
	return true
}

type logWriter struct{ sv *Server }

func (w logWriter) Write(p []byte) (int, error) {
	for _, l := range strings.Split(strings.TrimSpace(string(p)), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			w.sv.logf("%s", l)
		}
	}
	return len(p), nil
}

var _ io.Writer = logWriter{}

// launch starts the orchestrator for dir with smithy agent --bg --profile auto.
func (sv *Server) launch(dir string) error {
	exe, err := sv.exe()
	if err != nil {
		return err
	}
	if err := sv.sandboxReady(sv.hb.Agent); err != nil {
		return err
	}
	if err := os.MkdirAll(SessionsDir(), 0o700); err != nil {
		return err
	}
	ts := now().Format("20060102-150405")
	prompt := filepath.Join(SessionsDir(), ts+".prompt.md")
	log := filepath.Join(SessionsDir(), ts+".log")
	hours := SessionHours()
	if err := os.WriteFile(prompt, []byte(Prompt(dir, hours)), 0o600); err != nil {
		return err
	}
	cmd := exec.Command(exe, "agent", "--bg", "--profile", "auto", "--timeout", strconv.FormatFloat(hours*60, 'f', -1, 64),
		"--cwd", sv.Opt.Cwd, "--log", log, prompt)
	cmd.Dir = sv.Opt.Cwd
	env := append(agents.Scrub(os.Environ()), sandbox.SandboxRoleEnv+"=orchestrator")
	if sv.hb.Agent != "custom" {
		env = append(env, "AGENT_CLI="+sv.hb.Agent)
	}
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return err
	}
	f := strings.SplitN(strings.TrimSpace(string(out)), " ", 2)
	if len(f) < 2 {
		return fmt.Errorf("smithy agent printed %q, not <pid> <log>", strings.TrimSpace(string(out)))
	}
	pid, err := strconv.Atoi(f[0])
	if err != nil {
		return fmt.Errorf("smithy agent printed %q, not <pid> <log>", strings.TrimSpace(string(out)))
	}
	sv.hb.SessionPID, sv.hb.SessionLog, sv.hb.SessionAt, sv.hb.SessionDir, sv.hb.SessionPS = pid, f[1], now(), dir, procStart(pid)
	b, _ := json.Marshal(Session{PID: pid, Log: f[1], Dir: dir, At: sv.hb.SessionAt, Start: sv.hb.SessionPS})
	return fsx.WriteAtomic(LockFile(), append(b, '\n'), 0o600)
}

func sandboxReadyFor(agent string) error {
	mode, err := sandbox.SandboxMode()
	if err == nil {
		err = sandbox.SandboxCheckAgent(mode, agent, sandbox.HostProbe())
	}
	if err != nil {
		return fmt.Errorf("auto.sandbox: %v; nothing launches until it is fixed (smithy doctor)", err)
	}
	return nil
}

// View draws the live serve view until done closes or the user stops serve; logs carries each
// event line. smithy wires stats.RunServeView here (charm modules stay in apps/cli/internal/surface/tui).
type View func(done <-chan struct{}, sv *Server, logs <-chan string) error

// Hooks let smithy daemon wrap the serve loop: Tap sees every event line; Started runs once the
// loop holds its lock and returns the function that undoes it when serve ends.
type Hooks struct {
	Tap     func(line string)
	Started func(sv *Server) (stop func(), err error)
	// Quiet drops the plain log lines printed when there is no view (an in-process daemon under a TUI).
	Quiet bool
}

// ServeMain runs `smithy auto serve`. view is used when stdout is a terminal; otherwise (or with
// a nil view) each event is one plain line.
func ServeMain(args []string, view View) int {
	return ServeMainHooks(context.Background(), "smithy auto serve", args, view, Hooks{})
}

// ServeMainHooks is ServeMain under another command name, with hooks. Cancelling ctx stops serve
// like a signal does.
func ServeMainHooks(parent context.Context, name string, args []string, view View, h Hooks) int {
	var o ServeOptions
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help":
			fmt.Println(ServeUsage)
			return 0
		case "--once":
			o.Once = true
		case "--agent", "--max-hours":
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, name+": %s needs a value\n", a)
				return 2
			}
			i++
			if a == "--agent" {
				o.Agent = args[i]
				continue
			}
			f, err := strconv.ParseFloat(args[i], 64)
			if err != nil || f <= 0 {
				fmt.Fprintln(os.Stderr, name+": --max-hours takes a number > 0")
				return 2
			}
			o.MaxHours = f
		default:
			fmt.Fprintf(os.Stderr, name+": unexpected argument %s\n%s\n", a, ServeUsage)
			return 2
		}
	}
	if _, err := LoadSettings(); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 2
	}
	tty := view != nil && isTerminal(os.Stdout)
	logs := make(chan string, 64)
	var mu sync.Mutex
	var last string
	log := func(l string) {
		if h.Tap != nil {
			h.Tap(l)
		}
		mu.Lock()
		last = l
		mu.Unlock()
		if !tty {
			if !h.Quiet {
				fmt.Println(now().Format("2006-01-02 15:04:05"), l)
			}
			return
		}
		select {
		case logs <- l:
		default:
		}
	}
	ctx, cancel := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	sv, err := NewServer(o, log)
	if err != nil {
		fmt.Fprintln(os.Stderr, name+":", Clean(err.Error()))
		if errors.Is(err, agents.ErrNoCLI) {
			return 2
		}
		return 1
	}
	if h.Started != nil {
		stop, err := h.Started(sv)
		if err != nil {
			sv.release()
			fmt.Fprintln(os.Stderr, name+":", Clean(err.Error()))
			return 1
		}
		defer stop()
	}
	done := make(chan struct{})
	go func() {
		_ = sv.Run(ctx)
		close(done)
	}()
	if tty {
		if err := view(done, sv, logs); err != nil {
			fmt.Fprintln(os.Stderr, name+": view:", err)
		}
		cancel()
	}
	<-done
	if tty {
		mu.Lock()
		fmt.Println(last)
		mu.Unlock()
	}
	return 0
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// StopNotify turns off serve's own Telegram alerts (the daemon's notification layer sends them);
// call it before Run.
func (sv *Server) StopNotify() { sv.note = nil }
