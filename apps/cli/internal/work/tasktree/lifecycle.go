package tasktree

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
)

// TaskEnv carries the running task's id to the child, so what it spawns or asks names its parent.
const TaskEnv = "SMITHY_TASK_ID"

// RoleEnv is the caller's role when it is not a spawned task (default orchestrate).
const RoleEnv = "SMITHY_ROLE"

// TokenEnv carries the secret the runner issued its task: only it proves which task a caller is.
const TokenEnv = "SMITHY_TASK_TOKEN"

// ErrNoIdentity means a caller inside a task could not prove which one.
var ErrNoIdentity = errors.New("task identity not proven")

var (
	// ErrRejected means the spawn was refused; the task is stored as rejected with the reason.
	ErrRejected = errors.New("rejected")
	// ErrTimeout means await ran out of time before the task reached a state to act on.
	ErrTimeout = errors.New("timeout")
)

// Launcher starts and stops the process that runs a task (smithy spawn-run <id>, detached).
type Launcher interface {
	Start(t Task) (pid int, err error)
	Stop(t Task) error
	Alive(pid int) bool
}

// AgentRun is one child agent run: the brief (Prompt, also in PromptFile), the roster model id
// ("" for the harness default), the env to add and Attempt, which records one model try on the task.
type AgentRun struct {
	ID, Role, Model, Prompt, PromptFile, Cwd, Log, Title string
	Env                                                  map[string]string
	Attempt                                              func(string)
}

// Tree spawns, awaits, cancels and answers tasks. Dir holds each task's prompt, log and result
// files; Agent runs one child and returns its exit code and last message; Started, when set, is
// told a child started and returns the call that reports its end; Resolved, when set, is told
// the model a spawn resolved to ("" for the harness default) and why; Stopped, when set, is told
// each task cancel stopped, whose runner can no longer report its own end.
type Tree struct {
	S         *Store
	Roster    func() (roster.Roster, error)
	Installed func(harness string) bool
	Launch    Launcher
	Agent     func(ctx context.Context, r AgentRun) (exit int, last string)
	Started   func(t Task) (end func(State))
	Resolved  func(model, note string)
	Stopped   func(t Task)
	Same      func(pid int, start string) bool
	ProcStart func(pid int) string
	Dir       string
	Poll      time.Duration
}

// Req asks for one child. Parent is the spawning task ("" from a session, whose role is
// ParentRole, default orchestrate). Give Role, Model or both.
type Req struct {
	Parent, ParentRole, Role, Model, Prompt, Cwd string
}

func newID() string {
	b := make([]byte, 5)
	rand.Read(b)
	return "t-" + hex.EncodeToString(b)
}

func (tr *Tree) poll() time.Duration {
	if tr.Poll > 0 {
		return tr.Poll
	}
	return time.Second
}

// Spawn checks the request against the roster (the parent role's spawn list, max_depth), writes
// the task and launches it when a running slot is free (otherwise it waits as submitted, FIFO).
// A refused spawn is stored as rejected and returns its id with ErrRejected.
func (tr *Tree) Spawn(_ context.Context, q Req) (string, error) {
	r, err := tr.Roster()
	if err != nil {
		return "", err
	}
	t := Task{ID: newID(), Parent: q.Parent, Depth: 1, Role: q.Role, Prompt: q.Prompt, Cwd: q.Cwd, State: Submitted}
	parentRole := q.ParentRole
	if parentRole == "" {
		parentRole = roster.Orchestrate
	}
	if q.Parent != "" {
		p, err := tr.S.Get(q.Parent)
		if err != nil {
			return "", fmt.Errorf("parent %s: %w", q.Parent, err)
		}
		t.Depth, parentRole = p.Depth+1, p.Role
		if p.State.Terminal() {
			t.State, t.Reason = Rejected, fmt.Sprintf("parent %s is %s", p.ID, p.State)
		}
	}
	reason := t.Reason
	if reason == "" {
		reason = tr.check(r, &t, parentRole, q.Model)
	}
	if reason != "" {
		t.State, t.Reason = Rejected, reason
	}
	if err := tr.S.Insert(t); err != nil {
		return "", err
	}
	if reason != "" {
		return t.ID, fmt.Errorf("%w: %s", ErrRejected, reason)
	}
	return t.ID, tr.Drain()
}

func (tr *Tree) check(r roster.Roster, t *Task, parentRole, model string) string {
	max := r.Limits.MaxDepth
	if max <= 0 {
		max = roster.DefaultLimits.MaxDepth
	}
	if t.Depth > max {
		return fmt.Sprintf("depth %d is over roster.limits.max_depth %d", t.Depth, max)
	}
	allowed := r.Roles[parentRole].Spawn
	if model != "" {
		e, ok := r.Find(model)
		if !ok {
			return "model " + model + " is not in the roster"
		}
		if t.Role == "" {
			for _, role := range e.Roles {
				if slices.Contains(allowed, role) {
					t.Role = role
					break
				}
			}
		}
		if t.Role == "" || !slices.Contains(e.Roles, t.Role) {
			return "model " + model + " has no role that " + parentRole + " may spawn"
		}
		if e.Tier == roster.Top && t.Role != roster.Decide {
			return "model " + model + " is tier top, which only the decide role may use"
		}
		t.Model = e.ID
	}
	if t.Role == "" {
		return "give a role or a model"
	}
	if _, ok := r.Roles[t.Role]; !ok {
		return "unknown role " + t.Role
	}
	if !slices.Contains(allowed, t.Role) {
		return fmt.Sprintf("role %s may not spawn %s (its spawn list: %s)", parentRole, t.Role, strings.Join(allowed, ", "))
	}
	if t.Model == "" {
		e, why, err := roster.Resolve(r, t.Role, roster.Cheap, tr.Installed)
		note := strings.Join(why, "; ")
		if err != nil {
			note += "; no roster model for role " + t.Role + ": the harness default (a spawned task has nobody to ask; smithy roster model add <id> --roles " + t.Role + ")"
		} else {
			t.Model = e.ID
		}
		t.Attempts = append(t.Attempts, note)
		if tr.Resolved != nil {
			tr.Resolved(t.Model, note)
		}
	}
	return ""
}

// Drain fails open tasks whose runner died, then launches submitted tasks, oldest first, while
// fewer than roster.limits.max_running run. Each launch first claims its slot atomically.
func (tr *Tree) Drain() error {
	r, err := tr.Roster()
	if err != nil {
		return err
	}
	max := r.Limits.MaxRunning
	if max <= 0 {
		max = roster.DefaultLimits.MaxRunning
	}
	open, err := tr.S.List(Submitted, Working, InputRequired)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range open {
		reason := ""
		switch {
		case t.PID > 0 && tr.Launch != nil && !tr.Launch.Alive(t.PID):
			reason = deadRunner
		case t.PID == -1 && time.Since(t.Updated) > staleClaim:
			reason = "launch: the spawner stopped before the runner started"
		}
		if reason != "" {
			if _, err := tr.S.Move(t.ID, Failed, func(x *Task) { x.Reason = reason }); err != nil {
				errs = append(errs, err)
			}
		}
	}
	for _, t := range open {
		if t.State != Submitted || t.PID != 0 {
			continue
		}
		ok, err := tr.S.Claim(t.ID, max)
		if err != nil {
			errs = append(errs, err)
			break
		}
		if !ok {
			continue
		}
		pid, err := tr.Launch.Start(t)
		if err != nil {
			if _, merr := tr.S.Move(t.ID, Failed, func(x *Task) { x.Reason = "launch: " + err.Error() }); merr != nil {
				errs = append(errs, merr)
			}
			continue
		}
		if pid > 0 {
			if err := tr.S.SetPID(t.ID, pid); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

const deadRunner = "the runner process ended without a result"

const staleClaim = time.Minute

// Get reads a task.
func (tr *Tree) Get(id string) (Task, error) { return tr.S.Get(id) }

// Await waits until the task is terminal or needs input (its question is in the task), or
// timeout passes (ErrTimeout, with the task as it is). A working task whose runner died fails.
func (tr *Tree) Await(ctx context.Context, id string, timeout time.Duration) (Task, error) {
	end := time.Now().Add(timeout)
	for {
		t, err := tr.S.Get(id)
		if err != nil {
			return t, err
		}
		if t.State.Terminal() || t.State == InputRequired {
			return t, nil
		}
		if t.PID > 0 && tr.Launch != nil && !tr.Launch.Alive(t.PID) {
			if ok, _ := tr.S.Move(id, Failed, func(x *Task) { x.Reason = deadRunner }); ok {
				continue
			}
		}
		if !time.Now().Before(end) {
			return t, ErrTimeout
		}
		select {
		case <-ctx.Done():
			return t, ctx.Err()
		case <-time.After(min(tr.poll(), time.Until(end)+time.Millisecond)):
		}
	}
}

// Cancel cancels the task and every open task below it; n is how many changed.
func (tr *Tree) Cancel(id string) (n int, err error) {
	if _, err := tr.S.Get(id); err != nil {
		return 0, err
	}
	ids, err := tr.S.Subtree(id)
	if err != nil {
		return 0, err
	}
	for _, x := range ids {
		t, _ := tr.S.Get(x)
		if ok, _ := tr.S.Move(x, Cancelled, func(t *Task) { t.Reason = "cancelled" }); ok {
			n++
			if t.PID > 0 && tr.Launch != nil {
				_ = tr.Launch.Stop(t)
			}
			if tr.Stopped != nil {
				tr.Stopped(t)
			}
		}
	}
	return n, tr.Drain()
}

// Answer answers a task waiting in input_required; it goes back to working.
func (tr *Tree) Answer(id, text string) error {
	t, err := tr.S.Get(id)
	if err != nil {
		return err
	}
	if t.State != InputRequired {
		return fmt.Errorf("task %s is %s, not input_required", id, t.State)
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("empty answer")
	}
	if ok, err := tr.S.Move(id, Working, func(t *Task) { t.Answer, t.Question = text, "" }); !ok {
		return fmt.Errorf("task %s ended before the answer: %v", id, err)
	}
	return nil
}

// Ask is the child side: it puts its own task in input_required with question and waits for the
// parent's answer. Children never ask the user.
func (tr *Tree) Ask(ctx context.Context, id, question string) (string, error) {
	if ok, err := tr.S.Move(id, InputRequired, func(t *Task) { t.Question, t.Answer = question, "" }); !ok {
		return "", fmt.Errorf("task %s cannot ask now: %v", id, err)
	}
	for {
		t, err := tr.S.Get(id)
		if err != nil {
			return "", err
		}
		if t.State.Terminal() {
			return "", fmt.Errorf("task %s is %s", id, t.State)
		}
		if t.State == Working && t.Answer != "" {
			return t.Answer, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(tr.poll()):
		}
	}
}

// Run is the runner process body: it moves the task to working, runs the child with the brief
// asking for the result file, then stores the child's result, or one built from its exit code,
// git state and last message when the file is missing or malformed. No retry.
func (tr *Tree) Run(ctx context.Context, id string) error {
	tok := newToken()
	if ok, err := tr.S.Move(id, Working, func(t *Task) {
		t.PID, t.Token = os.Getpid(), hashToken(tok)
		if tr.ProcStart != nil {
			t.Start = tr.ProcStart(t.PID)
		}
	}); !ok {
		if err == nil {
			err = fmt.Errorf("task %s is not open", id)
		}
		return err
	}
	t, err := tr.S.Get(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tr.Dir, 0o700); err != nil {
		return err
	}
	base := filepath.Join(tr.Dir, id)
	resFile, promptFile := base+".result", base+".prompt.md"
	os.Remove(resFile)
	brief := Brief(t.Prompt, resFile)
	if err := os.WriteFile(promptFile, []byte(brief), 0o600); err != nil {
		return err
	}
	var end func(State)
	if tr.Started != nil {
		end = tr.Started(t)
	}
	attempt := func(s string) { _, _ = tr.S.Edit(id, func(x *Task) { x.Attempts = append(x.Attempts, s) }) }
	exit, last := tr.Agent(ctx, AgentRun{ID: id, Role: t.Role, Model: t.Model, Prompt: brief, PromptFile: promptFile, Cwd: t.Cwd, Log: base + ".log",
		Title: Title(t.Prompt, id), Attempt: attempt,
		Env: map[string]string{ResultEnv: resFile, TaskEnv: id, RoleEnv: t.Role, TokenEnv: tok}})
	b, _ := os.ReadFile(resFile)
	res, perr := ParseResult(string(b))
	if perr != nil {
		res = BuildResult(exit, changed(t.Cwd), last)
		_ = os.WriteFile(resFile, []byte(res.String()), 0o600)
	}
	state := Completed
	if exit != 0 || res.Done == "failed" {
		state = Failed
	}
	_, merr := tr.S.Move(id, state, func(x *Task) {
		x.Result, x.Token = res.String(), ""
		if state == Failed {
			x.Reason = fmt.Sprintf("exit code %d", exit)
		}
	})
	if end != nil {
		final, _ := tr.S.Get(id)
		end(final.State)
	}
	return errors.Join(merr, tr.Drain())
}

// Caller is the task a caller runs in: the one its token names, or none (a session) when no
// token is given and no open task's runner is among ancestors (the caller's pid and its parents').
// A caller under a runner without a valid token is ErrNoIdentity: it never becomes a root.
func (tr *Tree) Caller(token string, ancestors []int) (Task, error) {
	if token != "" {
		t, err := tr.S.ByToken(hashToken(token))
		if errors.Is(err, ErrNotFound) {
			return Task{}, fmt.Errorf("%w: the token names no task", ErrNoIdentity)
		}
		if err != nil {
			return Task{}, err
		}
		if t.State.Terminal() {
			return Task{}, fmt.Errorf("%w: task %s is %s", ErrNoIdentity, t.ID, t.State)
		}
		return t, nil
	}
	open, err := tr.S.List(Submitted, Working, InputRequired)
	if err != nil {
		return Task{}, err
	}
	for _, t := range open {
		if t.PID > 0 && slices.Contains(ancestors, t.PID) && (tr.Same == nil || tr.Same(t.PID, t.Start)) {
			return Task{}, fmt.Errorf("%w: this runs inside task %s without its %s", ErrNoIdentity, t.ID, TokenEnv)
		}
	}
	return Task{}, nil
}

// Within checks id is below caller in the tree; a session ("") reaches every task.
func (tr *Tree) Within(caller, id string) error {
	if caller == "" {
		return nil
	}
	cur := id
	for range 64 {
		t, err := tr.S.Get(cur)
		if err != nil {
			return err
		}
		if t.Parent == caller {
			return nil
		}
		if t.Parent == "" {
			break
		}
		cur = t.Parent
	}
	return fmt.Errorf("task %s is not below task %s", id, caller)
}

func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// Title is a task's display name: the brief's first heading or line, else its id.
func Title(prompt, id string) string {
	for l := range strings.SplitSeq(prompt, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
		if l != "" {
			if r := []rune(l); len(r) > 80 {
				l = string(r[:79]) + "…"
			}
			return l
		}
	}
	return id
}

func changed(dir string) []string {
	if dir == "" {
		return nil
	}
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return nil
	}
	var files []string
	for l := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if len(l) > 3 {
			files = append(files, strings.TrimSpace(l[3:]))
		}
	}
	return files
}
