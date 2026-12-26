package main

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/guard"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/memory"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/proxy"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

const mcpUsage = `usage: smithy mcp [--readonly]
An MCP server on stdin/stdout that smithy agent gives every driven CLI:
  search       search the working folder (smithy search's engines and caps)
  board_*      list, show, claim and set tasks of the built-in tracker
  memory_*     search, add, update and forget smithy memory (user and project scope)
  secret_call  call an API with secret:<name> through the egress proxy; the key never returns
  config_get, config_set
               read settings; change one with smithy config set's checks (no secrets, no
               owner-only keys; off for autonomous and launched workers)
  ask          ask the user a decision through smithy daemon (on the run's card in warden) and wait
  send, inbox, start_session
               in a daemon session (SMITHY_SESSION_KEY): message its parent, children or siblings,
               read what they sent, start a child session in the same project
  task_run, task_output
               in a daemon session: run a test, build or long command in the background; its
               digested result arrives later as a message in the session
  model, merge, issue, routine, wake, bot
               in the session of a bot: the model a person names, merging what it built, filing
               an issue, its routines, coming back later, asking or proposing another bot
  mode         in a daemon session: ask the person who merges (auto or manual)
--readonly keeps search, board_list, board_show, memory_search and config_get. Inputs are validated and output is capped.`

// asker says who a secret_call comes from, for the question the user approves: what smithy started
// this server for, and the folder it works in.
func asker(cwd string) string {
	who := "an agent"
	if v := cmp.Or(os.Getenv("SMITHY_MCP_CARD"), os.Getenv(agents.WorkerEnv)); v != "" {
		who = "worker " + v
	} else if v := os.Getenv(tasktree.TaskEnv); v != "" {
		who = "task " + v
	} else if v := os.Getenv("SMITHY_SESSION"); v != "" {
		who = "session " + v
	}
	return who + " in " + cwd
}

// unattended reports whether smithy started this server for a worker or a background task, not for a
// conversation with a person.
func unattended() bool {
	return cmp.Or(os.Getenv("SMITHY_MCP_CARD"), os.Getenv(agents.WorkerEnv), os.Getenv("SMITHY_MCP_WORKER"), os.Getenv(tasktree.TaskEnv)) != ""
}

func askDaemon() (mcp.Asker, error) {
	a, err := daemon.LocalAsker()
	if err != nil {
		return nil, err
	}
	return a, nil
}

func registerMcp() {
	if exe, err := os.Executable(); err == nil {
		agents.KitMCP = []string{exe, "mcp"}
		agents.KitGuard = guard.HookSettings
	}
	agents.KitMemory = memoryBlock
	agents.APIMemory = apiMemory
	guard.HookGuard = func() guard.Guard {
		return guard.Guard{Connect: func() (guard.Asker, error) {
			a, err := daemon.LocalAsker()
			if err != nil {
				return nil, err
			}
			return a, nil
		}}
	}
	register("mcp", harnessSummary["mcp"], mcpUsage, "--readonly --external= --apps", func(args []string) int {
		if len(args) == 2 && args[0] == "--external" {
			return runExternalMCP(args[1])
		}
		if len(args) == 1 && args[0] == "--apps" {
			return runApps()
		}
		ro := len(args) == 1 && args[0] == "--readonly"
		if len(args) > 0 && !ro {
			fmt.Fprintln(os.Stderr, mcpUsage)
			return 2
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		card := os.Getenv("SMITHY_MCP_CARD")
		tools := []mcp.Tool{mcp.SearchTool(cwd)}
		if st, err := store.Open(store.DefaultPath()); err == nil {
			defer st.Close()
			for _, t := range mcp.BoardTools(board.New(st), card) {
				if !ro || t.Name == "board_list" || t.Name == "board_show" {
					tools = append(tools, t)
				}
			}
			mem := memory.New(st)
			src := memory.Source{Agent: os.Getenv("SMITHY_MEMORY_AGENT"), Session: os.Getenv("SMITHY_SESSION")}
			tools = append(tools, mcp.MemoryTools(mem, memory.ProjectID(cwd), src, ro)...)
		} else {
			fmt.Fprintln(os.Stderr, "smithy mcp: board and memory off:", err)
		}
		cfg := mcp.ConfigTools(card != "" || os.Getenv(agents.WorkerEnv) != "" || os.Getenv("SMITHY_MCP_WORKER") != "")
		if ro {
			cfg = cfg[:1]
		}
		tools = append(tools, cfg...)
		if !ro {
			p := &proxy.Proxy{Secrets: auth.Secret, Approve: proxy.EventsApprover(events.SecretWait, time.Second, asker(cwd), os.Getenv("SMITHY_SESSION")),
				Log: func(e proxy.Entry) {
					if e.Status >= 400 {
						_ = events.AppendProxy(events.Event{Kind: "proxy_denied", Detail: fmt.Sprintf("%s %s %s %s %d", e.Kind, e.Name, e.Method, e.Host, e.Status)})
					}
				}}
			tools = append(tools, mcp.SecretTool(p))
			inTask := os.Getenv(tasktree.TaskEnv) != ""
			if !inTask {
				tools = append(tools, mcp.AskTool(card, 2*time.Second, askDaemon))
			}
			cmds, done := taskCommands(caller())
			defer done()
			tools = append(tools, childTools(mcp.Tools(cmds), inTask)...)
		} else {
			tools = append(tools, mcp.Tool{Name: "time", Description: "The current local time and time zone.", Schema: mcp.Object(map[string]any{}),
				Call: func(context.Context, mcp.Args) (string, error) { return mcp.Now(time.Now()), nil }})
		}
		if key := os.Getenv("SMITHY_SESSION_KEY"); key != "" && !ro {
			if !unattended() {
				tools = append(tools, mcp.ModeTool(askDaemon), mcp.PersonTool(func() (mcp.People, error) {
					a, err := daemon.LocalAsker()
					if err != nil {
						return nil, err
					}
					return &api.BusClient{C: a.C, Key: key}, nil
				}))
				if os.Getenv(agents.ChatEnv) != "" {
					tools = append(tools, mcp.ChatTools(func() (mcp.Chat, error) {
						a, err := daemon.LocalAsker()
						if err != nil {
							return nil, err
						}
						return &api.BusClient{C: a.C, Key: key}, nil
					})...)
				}
			}
			tools = append(tools, mcp.BusTools(os.Getenv("SMITHY_SESSION"), func() (mcp.Bus, error) {
				a, err := daemon.LocalAsker()
				if err != nil {
					return nil, err
				}
				return busAdapter{&api.BusClient{C: a.C, Key: key}}, nil
			})...)
			tools = append(tools, mcp.TaskTools(func() (mcp.Tasker, error) {
				a, err := daemon.LocalAsker()
				if err != nil {
					return nil, err
				}
				return &api.BusClient{C: a.C, Key: key}, nil
			})...)
		}
		s := &mcp.Server{Name: "smithy", Version: version, Tools: tools, Allowed: config.MCPToolAllowed}
		if !ro {
			s.Prompts = onboardPrompts()
		}
		if err := s.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		return 0
	})
}

// runApps serves the user's connected apps to one session. The daemon holds their key and decides.
func runApps() int {
	key := os.Getenv("SMITHY_SESSION_KEY")
	s := &mcp.Server{Name: agents.AppsServer, Version: version, Tools: mcp.AppsTools(func() (mcp.Apps, error) {
		a, err := daemon.LocalAsker()
		if err != nil {
			return nil, err
		}
		a.C.HTTP = &http.Client{Timeout: agents.AppsWait}
		return &api.BusClient{C: a.C, Key: key}, nil
	})}
	if err := s.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "smithy mcp:", err)
		return 1
	}
	return 0
}

type busAdapter struct{ b *api.BusClient }

func (a busAdapter) Send(ctx context.Context, to, text string) (any, error) {
	return a.b.Send(ctx, to, text)
}

func (a busAdapter) Inbox(ctx context.Context, since int64) (any, error) {
	return a.b.Inbox(ctx, since)
}

func (a busAdapter) Start(ctx context.Context, agent, dir, msg string) (any, error) {
	return a.b.Start(ctx, api.BusStartReq{Agent: agent, Dir: dir, Message: msg})
}

// memoryBlock is the memory block for a run in cwd, ranked by its first message; "" when memory_search is turned off
// (mcp.tools.memory_search false), the store can't open or there is nothing saved.
func memoryBlock(cwd, first string) string {
	if !config.MCPToolAllowed("memory_search") {
		return ""
	}
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		return ""
	}
	defer st.Close()
	b, err := memory.New(st).Block(memory.ProjectID(cwd), memory.SessionHint(cwd, first), memory.Budget)
	if err != nil {
		return ""
	}
	return b
}

// apiMemory is the memory tools for an API run in cwd; nil when the store can't open. One store stays open for the process (a run, or the daemon's sessions).
func apiMemory(cwd string, readonly bool) apiloop.Tools {
	apiStore.once.Do(func() { apiStore.st, apiStore.err = store.Open(store.DefaultPath()) })
	if apiStore.err != nil {
		return nil
	}
	return mcp.APITools(mcp.MemoryTools(memory.New(apiStore.st), memory.ProjectID(cwd), memory.Source{Agent: "api", Session: os.Getenv("SMITHY_SESSION")}, readonly))
}

var apiStore struct {
	once sync.Once
	st   *store.Store
	err  error
}
