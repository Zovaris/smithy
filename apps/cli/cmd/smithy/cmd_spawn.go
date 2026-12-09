package main

import (
	"cmp"
	"context"
	"encoding/json"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

// announceEnv names the task a spawn-run's own agent run announces as; read once, then unset so
// the agents it starts announce under their own ids with the task as parent.
const announceEnv = "SMITHY_ANNOUNCE_ID"

func tasksDir() string { return filepath.Join(layout.Home(), "tasks") }

// openTree opens the task tree on smithy's database; close closes the database.
func openTree() (tr *tasktree.Tree, close func(), err error) {
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		return nil, nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	tr = &tasktree.Tree{
		S: tasktree.New(st.DB()),
		Roster: func() (roster.Roster, error) {
			r, _, err := roster.Current()
			return r, err
		},
		Installed: agents.HarnessInstalled,
		Launch:    tasktree.Proc{Exe: exe, Dir: tasksDir(), Running: auto.Alive},
		Agent:     runChild,
		Stopped: func(t tasktree.Task) {
			d, _ := json.Marshal(map[string]string{"status": tasktree.StatusCancelled, "detail": "cancelled"})
			_, _ = st.Append(store.Event{Kind: daemon.KindSessionStatus, Session: t.ID, Data: d})
		},
		Resolved: func(model, note string) {
			_ = events.Append(events.Event{Kind: "roster_resolve", Model: cmp.Or(model, "harness default"), Detail: note})
		},
		Dir: tasksDir(),
	}
	return tr, func() { st.Close() }, nil
}

// runChild runs one spawned agent in this (runner) process: its env set for the CLI it starts,
// headless and unattended (profile auto: no ask-the-user tool), on its model then the model's
// roster fallbacks, each try recorded on the task.
func runChild(_ context.Context, r tasktree.AgentRun) (int, string) {
	for k, v := range r.Env {
		os.Setenv(k, v)
	}
	os.Setenv(announceEnv, r.ID)
	os.Setenv(agents.ProfileEnv, "auto")
	rc := agents.RunModelChain(agents.Options{Cwd: r.Cwd, Log: r.Log, PromptFile: r.PromptFile, Profile: "auto", Role: r.Role, Title: r.Title}, r.Model, r.Attempt)
	b, _ := os.ReadFile(r.Log)
	last := strings.TrimSpace(string(b))
	if i := strings.LastIndex(last, "\n\n"); i >= 0 {
		last = last[i+2:]
	}
	if len(last) > 2000 {
		last = last[len(last)-2000:]
	}
	return rc, last
}

func caller() mcp.Caller {
	cwd, _ := os.Getwd()
	return callerIn(cwd)
}

func callerIn(cwd string) mcp.Caller {
	return mcp.Caller{Task: os.Getenv(tasktree.TaskEnv), Token: os.Getenv(tasktree.TokenEnv), Role: os.Getenv(tasktree.RoleEnv), Cwd: cwd, Ancestors: tasktree.Ancestors()}
}

// taskCommands is the command table with the tree opened on first use.
func taskCommands(who mcp.Caller) ([]mcp.Command, func()) {
	var tr *tasktree.Tree
	var closer func()
	open := func() (*tasktree.Tree, error) {
		if tr != nil {
			return tr, nil
		}
		t, c, err := openTree()
		if err != nil {
			return nil, err
		}
		tr, closer = t, c
		return tr, nil
	}
	return mcp.TaskCommands(open, who), func() {
		if closer != nil {
			closer()
		}
	}
}

var spawnHelp = map[string]string{
	"spawn": "start a child agent by role or model; prints its task id", "await": "wait for a spawned task's result",
	"get": "a spawned task's state and result", "cancel": "cancel a spawned task and its subtree",
	"answer": "answer a spawned task's question", "ask-parent": "a spawned task asks its parent",
	"time": "the current time and time zone",
}

func registerSpawn() {
	cmds, _ := taskCommands(mcp.Caller{})
	for _, c := range cmds {
		name := c.Name
		var flags []string
		for _, p := range c.Params {
			if !p.Positional {
				flags = append(flags, "--"+p.Name+"=")
			}
		}
		register(name, spawnHelp[name], c.Usage()+"\n\n"+c.Summary, strings.Join(flags, " "), func(args []string) int {
			table, done := taskCommands(caller())
			defer done()
			for _, c := range table {
				if c.Name != name {
					continue
				}
				a, err := c.ParseCLI(args)
				if err != nil {
					fmt.Fprintln(os.Stderr, "smithy "+name+":", err)
					return 2
				}
				out, code, err := c.Run(context.Background(), a)
				fmt.Print(out)
				if err != nil {
					fmt.Fprintln(os.Stderr, "smithy "+name+":", err)
					if code == 0 {
						code = 1
					}
				}
				return code
			}
			return 2
		})
	}
	register("spawn-run", "run one spawned task (started by spawn)", "smithy spawn-run <id>", "", func(args []string) int {
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: smithy spawn-run <id>")
			return 2
		}
		tr, done, err := openTree()
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy spawn-run:", err)
			return 1
		}
		defer done()
		if err := tr.Run(context.Background(), args[0]); err != nil {
			fmt.Fprintln(os.Stderr, "smithy spawn-run:", err)
			return 1
		}
		return 0
	})
	agents.APISpawn = func(cwd string) apiloop.Tools {
		cmds, _ := taskCommands(callerIn(cwd))
		return mcp.APITools(childTools(mcp.Tools(cmds), os.Getenv(tasktree.TaskEnv) != ""))
	}
	agents.Started = announce
}

// childTools drops ask_parent outside a spawned task.
func childTools(ts []mcp.Tool, inTask bool) []mcp.Tool {
	out := ts[:0:0]
	for _, t := range ts {
		if t.Name == "ask_parent" && !inTask {
			continue
		}
		out = append(out, t)
	}
	return out
}

// announce emits session_started{parent, role, model} for a headless run (a spawned task, a
// warden worker or a plain smithy agent) and session_status at its end.
func announce(o agents.Options, cli string) func(int) {
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		return func(int) {}
	}
	id := os.Getenv(announceEnv)
	os.Unsetenv(announceEnv)
	parent := os.Getenv("SMITHY_SESSION")
	if t := os.Getenv(tasktree.TaskEnv); t != "" && t != id {
		parent = t
	}
	if id != "" {
		if t, err := tasktree.New(st.DB()).Get(id); err == nil {
			parent = t.Parent
		}
	} else {
		b := make([]byte, 5)
		rand.Read(b)
		id = "h-" + hex.EncodeToString(b)
	}
	if w := os.Getenv(agents.WorkerEnv); w != "" && parent == "" {
		parent = "warden:" + w
	}
	role := o.Role
	if role == "" {
		role = os.Getenv(tasktree.RoleEnv)
	}
	title := cmp.Or(o.Title, filepath.Base(o.PromptFile))
	end := tasktree.Announce(st, tasktree.Start{ID: id, Agent: cli, Model: o.Model, Role: role, Parent: parent, Dir: o.Cwd, Title: title})
	return func(rc int) {
		status := tasktree.StatusDone
		if rc != 0 {
			status = tasktree.StatusFailed
		}
		if t, err := tasktree.New(st.DB()).Get(id); err == nil && t.State == tasktree.Cancelled {
			status = tasktree.StatusCancelled
		}
		end(status)
		st.Close()
	}
}
