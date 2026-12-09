package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

// Param is one argument of a command: a --flag on the CLI (or a positional, in order) and a
// property of the MCP tool, with the same name.
type Param struct {
	Name, Desc           string
	Int                  bool
	Required, Positional bool
}

// Command is one entry of the command table: the CLI command and the MCP tool are generated
// from it, so their names and arguments are the same. Run returns the text to print and the
// exit code (the MCP tool returns the text either way).
type Command struct {
	Name, Summary string
	Params        []Param
	Run           func(ctx context.Context, a Args) (out string, code int, err error)
}

// ToolName is the MCP tool's name: the command name with - as _.
func (c Command) ToolName() string { return strings.ReplaceAll(c.Name, "-", "_") }

// Tool is the command as an MCP tool.
func (c Command) Tool() Tool {
	props := map[string]any{}
	var req []string
	for _, p := range c.Params {
		if p.Int {
			props[p.Name] = Int(p.Desc)
		} else {
			props[p.Name] = Str(p.Desc)
		}
		if p.Required {
			req = append(req, p.Name)
		}
	}
	return Tool{Name: c.ToolName(), Description: c.Summary, Schema: Object(props, req...),
		Call: func(ctx context.Context, a Args) (string, error) {
			out, _, err := c.Run(ctx, a)
			return out, err
		}}
}

// Tools are the commands as MCP tools.
func Tools(cs []Command) []Tool {
	out := make([]Tool, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Tool())
	}
	return out
}

// Usage is the command's one-line CLI usage.
func (c Command) Usage() string {
	var b strings.Builder
	b.WriteString("smithy " + c.Name)
	for _, p := range c.Params {
		switch {
		case p.Positional:
			fmt.Fprintf(&b, " <%s>", p.Name)
		case p.Required:
			fmt.Fprintf(&b, " --%s <%s>", p.Name, p.Name)
		default:
			fmt.Fprintf(&b, " [--%s <%s>]", p.Name, p.Name)
		}
	}
	return b.String()
}

// ParseCLI reads CLI arguments (--name v, --name=v, then positionals in order) into Args.
func (c Command) ParseCLI(args []string) (Args, error) {
	a := Args{}
	byName := map[string]Param{}
	var pos []Param
	for _, p := range c.Params {
		byName[p.Name] = p
		if p.Positional {
			pos = append(pos, p)
		}
	}
	set := func(p Param, v string) error {
		if p.Int {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("--%s wants a number", p.Name)
			}
			a[p.Name] = float64(n)
			return nil
		}
		a[p.Name] = v
		return nil
	}
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			rest = append(rest, arg)
			continue
		}
		name, v, hasV := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		p, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown flag --%s\nusage: %s", name, c.Usage())
		}
		if !hasV {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--%s needs a value", name)
			}
			i++
			v = args[i]
		}
		if err := set(p, v); err != nil {
			return nil, err
		}
	}
	if len(rest) > len(pos) {
		return nil, fmt.Errorf("too many arguments\nusage: %s", c.Usage())
	}
	for i, v := range rest {
		if err := set(pos[i], v); err != nil {
			return nil, err
		}
	}
	for _, p := range c.Params {
		if _, ok := a[p.Name]; p.Required && !ok {
			return nil, fmt.Errorf("missing %s\nusage: %s", p.Name, c.Usage())
		}
	}
	return a, nil
}

// Caller is who runs a task command: the task it claims (TaskEnv), the token that proves it
// (TokenEnv), its role when not a task (RoleEnv), its working folder and its process ancestors
// (tasktree.Ancestors). Only the token makes a caller a task; a process under a task's runner
// without it is refused, never treated as a session.
type Caller struct {
	Task, Token, Role, Cwd string
	Ancestors              []int
}

// self is the caller's proven task id ("" for a session) and its role.
func (who Caller) self(tr *tasktree.Tree) (string, string, error) {
	t, err := tr.Caller(who.Token, who.Ancestors)
	if err != nil {
		return "", "", err
	}
	if t.ID != "" {
		return t.ID, t.Role, nil
	}
	if who.Task != "" {
		return "", "", fmt.Errorf("%w: %s=%s without a valid %s", tasktree.ErrNoIdentity, tasktree.TaskEnv, who.Task, tasktree.TokenEnv)
	}
	return "", who.Role, nil
}

// AwaitDefault is how long await waits without --timeout.
const AwaitDefault = 600

// TaskCommands are spawn, await, get, cancel, answer, ask-parent and time. tree opens the task tree.
func TaskCommands(tree func() (*tasktree.Tree, error), who Caller) []Command {
	open := func() (*tasktree.Tree, error) {
		t, err := tree()
		if err != nil {
			return nil, errors.New("the task store is not available: " + err.Error())
		}
		return t, nil
	}
	reach := func(x string) (*tasktree.Tree, error) {
		tr, err := open()
		if err != nil {
			return nil, err
		}
		me, _, err := who.self(tr)
		if err != nil {
			return nil, err
		}
		return tr, tr.Within(me, x)
	}
	id := Param{Name: "id", Desc: "task id", Required: true, Positional: true}
	return []Command{
		{Name: "spawn", Summary: "Start a child agent on a roster model by role (or model) with a prompt file; prints its task id at once. Then await it; never poll.",
			Params: []Param{{Name: "role", Desc: "the child's role (build, test, review, explore, ...)"}, {Name: "model", Desc: "a roster model id instead of resolving by role"},
				{Name: "prompt_file", Desc: "file holding the child's brief (relative to the working folder)", Required: true, Positional: true}},
			Run: func(ctx context.Context, a Args) (string, int, error) {
				role, err := a.Line("role", 32, false)
				if err != nil {
					return "", 2, err
				}
				model, err := a.Line("model", 300, false)
				if err != nil {
					return "", 2, err
				}
				pf, err := a.Line("prompt_file", 1000, true)
				if err != nil {
					return "", 2, err
				}
				if !filepath.IsAbs(pf) {
					pf = filepath.Join(who.Cwd, pf)
				}
				b, err := os.ReadFile(pf)
				if err != nil {
					return "", 1, err
				}
				if len(b) > 256<<10 || strings.TrimSpace(string(b)) == "" {
					return "", 2, errors.New("the prompt file must hold 1 byte to 256 KB")
				}
				tr, err := open()
				if err != nil {
					return "", 1, err
				}
				me, myRole, err := who.self(tr)
				if err != nil {
					return "", 1, err
				}
				tid, err := tr.Spawn(ctx, tasktree.Req{Parent: me, ParentRole: myRole, Role: role, Model: model, Prompt: string(b), Cwd: who.Cwd})
				if errors.Is(err, tasktree.ErrRejected) {
					t, _ := tr.Get(tid)
					return FormatTask(t), 1, nil
				}
				if err != nil {
					return "", 1, err
				}
				return tid + "\n", 0, nil
			}},
		{Name: "await", Summary: fmt.Sprintf("Wait for a task to end or ask a question (input_required: answer it); prints its state and result. Default timeout %ds; exit 124 on timeout.", AwaitDefault),
			Params: []Param{id, {Name: "timeout", Desc: "seconds to wait, 1-86400", Int: true}},
			Run: func(ctx context.Context, a Args) (string, int, error) {
				x, err := a.Line("id", 64, true)
				if err != nil {
					return "", 2, err
				}
				secs, err := a.Int("timeout", 1, 86400, AwaitDefault)
				if err != nil {
					return "", 2, err
				}
				tr, err := reach(x)
				if err != nil {
					return "", 1, err
				}
				t, err := tr.Await(ctx, x, time.Duration(secs)*time.Second)
				if errors.Is(err, tasktree.ErrTimeout) {
					return FormatTask(t), 124, nil
				}
				if err != nil {
					return "", 1, err
				}
				return FormatTask(t), 0, nil
			}},
		{Name: "get", Summary: "A task's state, model, question and result, without waiting.", Params: []Param{id},
			Run: func(_ context.Context, a Args) (string, int, error) {
				x, err := a.Line("id", 64, true)
				if err != nil {
					return "", 2, err
				}
				tr, err := reach(x)
				if err != nil {
					return "", 1, err
				}
				t, err := tr.Get(x)
				if err != nil {
					return "", 1, err
				}
				return FormatTask(t), 0, nil
			}},
		{Name: "cancel", Summary: "Cancel a task and every task it spawned.", Params: []Param{id},
			Run: func(_ context.Context, a Args) (string, int, error) {
				x, err := a.Line("id", 64, true)
				if err != nil {
					return "", 2, err
				}
				tr, err := reach(x)
				if err != nil {
					return "", 1, err
				}
				n, err := tr.Cancel(x)
				if err != nil {
					return "", 1, err
				}
				return fmt.Sprintf("cancelled %d task(s)\n", n), 0, nil
			}},
		{Name: "answer", Summary: "Answer a child task waiting in input_required; it goes back to working.",
			Params: []Param{id, {Name: "text", Desc: "the answer", Required: true, Positional: true}},
			Run: func(_ context.Context, a Args) (string, int, error) {
				x, err := a.Line("id", 64, true)
				if err != nil {
					return "", 2, err
				}
				txt, err := a.String("text", 8<<10, true)
				if err != nil {
					return "", 2, err
				}
				tr, err := reach(x)
				if err != nil {
					return "", 1, err
				}
				if err := tr.Answer(x, txt); err != nil {
					return "", 1, err
				}
				return "answered " + x + "\n", 0, nil
			}},
		{Name: "ask-parent", Summary: "From a spawned task only: ask the agent that spawned you a question and wait for its answer. You cannot ask the user.",
			Params: []Param{{Name: "question", Desc: "one question, with the options and their trade-offs", Required: true, Positional: true},
				{Name: "timeout", Desc: "seconds to wait, 1-86400 (default 3600)", Int: true}},
			Run: func(ctx context.Context, a Args) (string, int, error) {
				q, err := a.String("question", 2000, true)
				if err != nil {
					return "", 2, err
				}
				secs, err := a.Int("timeout", 1, 86400, 3600)
				if err != nil {
					return "", 2, err
				}
				tr, err := open()
				if err != nil {
					return "", 1, err
				}
				me, _, err := who.self(tr)
				if err != nil {
					return "", 2, err
				}
				if me == "" {
					return "", 2, errors.New("ask-parent runs only inside a spawned task (" + tasktree.TokenEnv + " unset)")
				}
				ctx, cancel := context.WithTimeout(ctx, time.Duration(secs)*time.Second)
				defer cancel()
				ans, err := tr.Ask(ctx, me, q)
				if err != nil {
					return "", 1, fmt.Errorf("no answer (%v); decide by the brief's rules and say so in your result", err)
				}
				return ans + "\n", 0, nil
			}},
		{Name: "time", Summary: "The current local time and time zone.",
			Run: func(context.Context, Args) (string, int, error) { return Now(time.Now()), 0, nil }},
	}
}

// Now is t as the time tool prints it: RFC 3339 with the offset, then the zone name.
func Now(t time.Time) string {
	return fmt.Sprintf("time: %s\nzone: %s\n", t.Format(time.RFC3339), zoneName(t))
}

func zoneName(t time.Time) string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	if p, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(p, "zoneinfo/"); ok {
			return name
		}
	}
	name, _ := t.Zone()
	return name
}

// FormatTask is a task as await, get and a rejected spawn print it: key: value lines, then its result.
func FormatTask(t tasktree.Task) string {
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, strings.ReplaceAll(v, "\n", " "))
		}
	}
	line("id", t.ID)
	line("state", string(t.State))
	line("role", t.Role)
	line("model", t.Model)
	line("parent", t.Parent)
	line("depth", strconv.Itoa(t.Depth))
	line("reason", t.Reason)
	line("question", t.Question)
	if t.Result != "" {
		b.WriteString("result:\n" + strings.TrimRight(t.Result, "\n") + "\n")
	}
	return b.String()
}
