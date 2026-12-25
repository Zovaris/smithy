package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Usage is the text for `smithy daemon --help`.
const Usage = `usage: smithy daemon [--bg] [--port <n>] [--mode <m>] [--linger <d>] [--persist] [--demo] [--agent <cli>] [--once] [--max-hours <n>]
       smithy daemon install|uninstall|status   (smithy daemon install --help)
Runs the auto loop (the one smithy auto serve ran) and a local API on 127.0.0.1:<daemon.port>
(default 7477), writing every event to ~/.smithy/smithy.db. In a terminal it shows the serve view
(Esc, q or Ctrl+C asks to stop); stopping leaves the orchestrator and its workers running. This
foreground form is for hosts (systemd, a server); on a laptop bare smithy starts the daemon itself.
  --bg         start detached; prints "<pid> <url>", log in ~/.smithy/daemon.log; lives as
               daemon.mode says (default linger: 5m after the last client, or until work ends)
  --mode       attached (exits ~10s after the last client closes), linger, or persistent (until
               smithy stop, the foreground default); running work always holds the exit
  --linger     with linger: how long after the last client (default daemon.linger, 5m)
  --persist    same as --mode persistent
  --port       listen port (default: daemon.port); the address is always loopback
  --demo       every session runs a scripted agent (tool calls, one decision): no CLI or key needed
  --agent, --once, --max-hours   as smithy auto serve
API (every request needs "Authorization: Bearer <~/.smithy/daemon.token>", or through tailscale
serve a Tailscale-User-Login listed in daemon.allow; anything else gets 401):
  GET  /v1/state                 pid, last seq, pending decisions, the loop's heartbeat, sessions {live,max,queued}
  GET  /v1/live                  WebSocket live channel (ADR 0018): topic "events" = every event, resumed by seq; ?ticket= from POST /v1/live/ticket for browsers
  POST /v1/hooks/github, /v1/hooks/linear   signed webhooks (secrets github_webhook, linear_webhook) published to gh/<repo>, linear/<team>
  GET  /v1/metrics               requests per route and live channel counters since start (this machine's token)
  POST /v1/decisions             {"id","answer"}: the first answer wins (200); later ones get
                                 the recorded outcome (409); a secret:<id> takes only deny (403)
  GET  /v1/guard                 the command and fetch guard lists and the suggested fetch allowlist
  POST /v1/guard/suggested       add every suggested host to guard.fetch_allow
  POST /v1/sessions              {"agent","dir","message"}: start a session (agent: a CLI name,
                                 acp:<cli> or api:<provider>/<model>; "" the last used); 201
  GET  /v1/sessions              every session with status working, needs_you, done or failed;
                                 ?dir= keeps the ones started in that folder or below;
                                 ?limit=&cursor=&status=&agent=&project=&q= pages them (max 500),
                                 with next_cursor and total; status=archived lists archived ones,
                                 background=1 only the runs started outside a chat, 0 leaves them out
  POST /v1/sessions/{id}/messages  {"text"}: the next user message (queued behind a turn); 202
  POST /v1/sessions/{id}/stop    cancel the turn; a later message goes on with the history
  POST /v1/sessions/{id}/compact summarize earlier context between turns; 202
  POST /v1/sessions/{id}/fork    {"at"}: a new session with the conversation up to message at
                                 (its event seq; 0 the last), same agent, model and folder,
                                 fork_of and fork_at set; the parent is untouched; 201
  POST /v1/sessions/{id}/cut     continue in a new session from the compact summary (made first when
                                 there is none) and the messages after it, same agent, model and
                                 folder; cut_to on the old session, cut_from on the new; 201
  POST /v1/sessions/{id}/btw     {"question","wait","thread"}: a side question btw.model answers
                                 from a snapshot after the thread's earlier {"question","answer"}
                                 turns, with no tools and outside the transcript; the answer
                                 goes to the live topic btw (and the reply with wait); 202 or 200
  POST /v1/sessions/{id}/handoff {"to","path"}: a subagent writes a handoff file (to starts a session on another agent with it)
  PUT  /v1/sessions/{id}/goal    {"goal"}: pin a goal ("" clears); each turn carries it and the
                                 daemon sends the next turn until GOAL MET/BLOCKED or a cap
  DELETE /v1/sessions/{id}/wakes/{wake}: a bot no longer comes back to that conversation by itself
  PUT  /v1/sessions/{id}/archive {"archived"}: hide it from session lists, or bring it back
  GET  /v1/usage/limits          each agent's plan windows (5 hour, weekly) from every source smithy has
  GET  /v1/migrate/sessions      ?limit=: the newest Claude Code, Codex and OpenCode sessions on this machine
  POST /v1/migrate/import        {"harness","ref","dir","to"}: continue one in smithy; 201
  GET  /v1/services              {"daemon":{pid,port},"auto":{enabled,sources,max_per_day,hours,running},
                                 "tend":{mode,prs},"tailscale":{serving,url},"webhooks":{github,linear}}
  PUT  /v1/auto                  {"enabled":bool}: auto.enabled; 200 with the auto object (next tick)
  PUT  /v1/tend                  {"mode":"off|watch|fix"}: tend.daemon; 200 with the tend object, 400 on a bad mode
  GET  /v1/storage               the smithy home by kind (sessions, archived, plans, smithy.db, memory,
                                 logs, caches, binaries) and the archived sessions older than ?days= (30)
  POST /v1/storage/clean         {"action":"sessions|vacuum|logs|caches","days"}: free it; {freed,removed}
  GET  /v1/storage/worktrees     each known project's linked worktrees: size, branch, PR, dirty, merged
  POST /v1/storage/worktrees/remove  {"repo","path","force"} or {"repo","merged":true}: a listed worktree
                                 of a known project; dirty needs force (409 otherwise), busy or locked never
Session events (session_* kinds, decision_asked for a permission) carry the session id on
the live events topic. api: agents run in the daemon, so tool calls stream live and a call the auto rules
refuse becomes a decision (perm:<id>/<n>) until someone answers; other agents run smithy agent
once per turn. A reply in a session's chat-connector thread is that session's next message.
Worker events (events.jsonl, the proxy log) are tailed into the store; proxy secret asks,
ready items and needs_decision items become decisions whose answers go back to the asker.
Stop a background daemon with: smithy stop.`

type flags struct {
	bg   bool
	port int
	// life is the lifecycle --mode, --linger or --persist gave; lifeSet is true then.
	life    Lifecycle
	lifeSet bool
	// demo runs every session on DemoRunner.
	demo bool
}

// Version is this binary's version, reported in GET /v1/state.
var Version = "dev"

func splitFlags(args []string) (flags, []string, error) {
	f := flags{port: -1}
	var rest []string
	var linger time.Duration
	value := func(i *int, name string) (string, error) {
		if *i+1 >= len(args) {
			return "", errors.New(name + " needs a value")
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		var v string
		var err error
		switch a {
		case "--port", "--mode", "--linger":
			if v, err = value(&i, a); err != nil {
				return f, nil, err
			}
		}
		switch a {
		case "--bg":
			f.bg = true
		case "--demo":
			f.demo = true
		case "--persist":
			f.life, f.lifeSet = Lifecycle{Mode: Persistent}, true
		case "--port":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 65535 {
				return f, nil, errors.New("--port takes a port number")
			}
			f.port = n
		case "--mode":
			m, err := ParseMode(v)
			if err != nil {
				return f, nil, errors.New("--mode takes attached, linger or persistent")
			}
			f.life, f.lifeSet = Lifecycle{Mode: m}, true
		case "--linger":
			if linger, err = ParseLinger(v); err != nil {
				return f, nil, errors.New("--linger takes a positive duration like 5m")
			}
		default:
			rest = append(rest, a)
		}
	}
	if linger > 0 {
		if !f.lifeSet {
			f.life, f.lifeSet = Lifecycle{Mode: Linger}, true
		}
		if f.life.Mode != Linger {
			return f, nil, errors.New("--linger goes with --mode linger")
		}
		f.life.Linger = linger
	}
	if f.lifeSet && f.life.Mode == Linger && f.life.Linger == 0 {
		f.life.Linger = DefaultLinger
		if l, err := ConfigLifecycle(); err == nil && l.Mode == Linger {
			f.life.Linger = l.Linger
		}
	}
	return f, rest, nil
}

// Running is the live daemon's info, or nil when none runs. The recorded pid counts only when
// it is alive and a smithy daemon answers hello at the recorded address: a daemon.json left in
// a volume names a pid that is unrelated now, and a pid with no start time reads as alive.
func Running() *Info {
	i, err := ReadInfo()
	if err != nil || i == nil || !auto.AliveAs(i.PID, i.PIDStart) || !answersAsSmithy(i.URL()) {
		return nil
	}
	return i
}

// answersAsSmithy reports whether base answers /v1/hello as a smithy daemon.
func answersAsSmithy(base string) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(base + "/v1/hello")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var h struct {
		Smithy bool `json:"smithy"`
	}
	return res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, 4<<10)).Decode(&h) == nil && h.Smithy
}

// discardStaleInfo removes a daemon.json that no running smithy daemon backs, so the next start
// writes its own.
func discardStaleInfo() {
	if i, err := ReadInfo(); err == nil && i != nil {
		_ = os.Remove(InfoFile())
	}
}

// Main runs `smithy daemon`.
func Main(args []string, view auto.View) int {
	if len(args) > 0 {
		switch args[0] {
		case "install", "uninstall", "status":
			return ServiceMain(args[0], args[1:], os.Stdout, os.Stderr)
		}
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Println(Usage)
			return 0
		}
	}
	f, rest, err := splitFlags(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy daemon:", err)
		return 2
	}
	if i := Running(); i != nil {
		fmt.Fprintf(os.Stderr, "smithy daemon: already running (pid %d, %s)\n", i.PID, i.URL())
		return 1
	}
	discardStaleInfo()
	if f.port < 0 {
		f.port, err = strconv.Atoi(config.Get("daemon.port", strconv.Itoa(DefaultPort)))
		if err != nil || f.port < 0 || f.port > 65535 {
			fmt.Fprintln(os.Stderr, "smithy daemon: daemon.port takes a port number")
			return 2
		}
	}
	if f.bg {
		life := f.life
		if !f.lifeSet {
			if life, err = ConfigLifecycle(); err != nil {
				fmt.Fprintln(os.Stderr, "smithy daemon:", err)
				return 2
			}
		}
		bgArgs := rest
		if f.demo {
			bgArgs = append([]string{"--demo"}, rest...)
		}
		i, err := StartBackground(f.port, life, bgArgs)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy daemon:", err)
			return 1
		}
		fmt.Println(i.PID, i.URL())
		return 0
	}
	life := f.life
	if !f.lifeSet {
		life = Lifecycle{Mode: Persistent}
	}
	return foreground(context.Background(), runOpts{name: "smithy daemon", port: f.port, args: rest, view: view, life: life, writeInfo: true, demo: f.demo})
}

// ConfigPort is daemon.port (default 7477).
func ConfigPort() (int, error) {
	port, err := strconv.Atoi(config.Get("daemon.port", strconv.Itoa(DefaultPort)))
	if err != nil || port < 0 || port > 65535 {
		return 0, errors.New("daemon.port takes a port number")
	}
	return port, nil
}

// Standalone runs a private daemon inside this process on a free loopback port until ctx ends:
// no daemon.json (other clients never find it) and no log lines on stdout. ready gets its
// address once it listens; the return is serve's exit code.
func Standalone(ctx context.Context, ready func(Info)) int {
	return foreground(ctx, runOpts{name: "smithy --standalone", port: 0, quiet: true, ready: ready})
}

// ServeOrAttach is `smithy auto serve`: it attaches to a running daemon,
// else runs one in the foreground with the same flags.
func ServeOrAttach(args []string, view auto.View) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Println(auto.ServeUsage)
			fmt.Println("Harness build: serve runs inside smithy daemon (local API, events in ~/.smithy/smithy.db); with a daemon running, it attaches and prints its events (Ctrl+C detaches).")
			return 0
		}
	}
	if err := auto.SetEnabled(true); err != nil {
		fmt.Fprintln(os.Stderr, "smithy auto serve:", text.Clean(err.Error()))
		return 1
	}
	if i := Running(); i != nil {
		return attach(i)
	}
	port, err := strconv.Atoi(config.Get("daemon.port", strconv.Itoa(DefaultPort)))
	if err != nil || port < 0 || port > 65535 {
		fmt.Fprintln(os.Stderr, "smithy auto serve: daemon.port takes a port number")
		return 2
	}
	return foreground(context.Background(), runOpts{name: "smithy auto serve", port: port, args: args, view: view, writeInfo: true})
}

type runOpts struct {
	name  string
	port  int
	args  []string
	view  auto.View
	life  Lifecycle // zero: never exit on its own
	quiet bool
	// writeInfo publishes ~/.smithy/daemon.json so bare smithy, chat and web find this daemon.
	writeInfo bool
	ready     func(Info)
	demo      bool
}

// lifeTick is how often WatchLife checks the exit rule.
var lifeTick = 2 * time.Second

// waitBounded waits for wg up to d and reports whether it finished.
func waitBounded(wg *sync.WaitGroup, d time.Duration) bool {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// readUntil runs f, a read of git, GitHub or Linear that can wait a long time on the network, and
// comes back when it is done or ctx ends, whichever is first: a stop never waits for it.
func readUntil(ctx context.Context, f func()) {
	if ctx.Err() != nil {
		return
	}
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func foreground(ctx context.Context, o runOpts) int {
	name, port := o.name, o.port
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: store: %v\n", name, err)
		return 1
	}
	defer st.Close()
	_ = os.Setenv(harness.DaemonChild, "1")
	for _, k := range []string{"SMITHY_SESSION", "SMITHY_SESSION_KEY"} {
		_ = os.Unsetenv(k) // a daemon started from a session is not that session
	}
	tok, err := LoadToken(TokenFile(), true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: token: %v\n", name, err)
		return 1
	}
	api, err := New(st, tok, AllowList(config.Get("daemon.allow", "")), nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 1
	}
	api.Version = Version
	if api.ID, err = LoadID(IDFile()); err != nil {
		fmt.Fprintf(os.Stderr, "%s: id: %v\n", name, err)
	}
	api.AllowFrom = allowReader(2 * time.Second)
	if api.Origins, err = OriginList(config.Get("daemon.origins", "")); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 1
	}
	SweepPastes(PasteRoot(), 24*time.Hour)
	if !o.demo {
		api.ReconcileDefault()
	}
	defer api.ClosePastes()
	defer api.StopJobs()
	if o.demo {
		api.Runners = DemoRunner
		api.Ready = DemoReady
		api.Links = DemoLinker()
		api.StatsDemo = true
	}
	api.Pair = &Pairing{File: DevicesFile()}
	host, _ := os.Hostname()
	api.Push = &Pusher{File: PushFile(), KeyFile: VAPIDFile(), Server: host, Devices: api.Pair.cached}
	if api.TrustedProxies, err = TrustedProxyList(config.Get("daemon.trusted_proxies", "")); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 1
	}
	api.ServersFile = remote.File()
	api.Reach = func(ctx context.Context) remote.Invite { return reach(ctx, port) }
	api.HookBase = fmt.Sprintf("http://127.0.0.1:%d", port)
	api.Peers = remote.Discoverer{Status: remote.TailscaleStatus}.Discover
	api.Route = api.RouteChat(RouteBack)
	tctx, stopTails := context.WithCancel(context.Background())
	var bg sync.WaitGroup
	defer func() {
		stopTails()
		if !waitBounded(&bg, 5*time.Second) {
			fmt.Fprintf(os.Stderr, "%s: background loops still running after 5s; exiting anyway\n", name)
		}
	}()
	spawn := func(f func()) { bg.Add(1); go func() { defer bg.Done(); f() }() }
	api.Ctx = tctx
	_ = api.Resume()
	spawn(func() {
		api.RunTails(tctx, time.Second, &Tail{Path: events.File(), Source: "tail:events"}, &Tail{Path: events.ProxyFile(), Source: ProxySource})
	})
	spawn(func() { api.ExpireSecrets(tctx, time.Second) })
	spawn(func() { api.RunWakes(tctx, time.Minute) })
	spawn(func() { api.PickUpEvery(tctx, time.Second) })
	api.Tend = NewTender()
	api.Tend.Sources = func() []TendRef { return mergeRefs(TendSources(), api.SessionTendRefs()) }
	api.Tend.Slow = func() bool { return api.HooksLive("github") }
	api.Tend.OnTick = api.tendChanged
	spawn(func() { api.Tend.Run(tctx, 2*time.Minute) })
	if api.Links == nil {
		api.Links = NewLinker()
	}
	api.Links.Slow = func() bool { return api.HooksLive("github") && (api.HooksLive("linear") || !linearConfigured()) }
	spawn(func() { api.Links.Run(tctx, api, 15*time.Second) })
	spawn(func() { api.WatchServers(tctx, 30*time.Second) })
	spawn(func() { api.WatchDevices(tctx, 10*time.Second) })
	if !o.demo {
		api.Changes = NewChanges()
		spawn(func() { api.Changes.Run(tctx, api, 20*time.Second) })
		spawn(func() { api.RunWorktreeSweep(tctx, 15*time.Minute) })
		spawn(func() { api.RunArchiveSweep(tctx, 15*time.Minute) })
		if n := api.ArchiveTurnSessions(); n > 0 {
			api.note("sessions: archived " + strconv.Itoa(n) + " chat-turn session(s)")
		}
	}
	api.Workflows = api.NewWorkflows(workflow.Store{Dir: workflow.Home(), Grace: scheduleGrace()})
	api.Workflows.Missed(time.Now())
	spawn(func() { api.Workflows.Loop(tctx) })
	conns, cerr := connect.FromConfig()
	if cerr != nil {
		fmt.Fprintf(os.Stderr, "%s: chat connectors: %s\n", name, text.Clean(cerr.Error()))
	}
	own := []connect.Connector{api.Inbox()}
	if api.Push != nil {
		own = append(own, api.Push)
	}
	conns = append(conns, own...)
	if len(conns) > 0 {
		hub := &connect.Hub{Conns: conns, File: connect.File(), Kinds: inboxKinds, Input: api.Input,
			Start: api.ChatStart, Free: FreeAnswer, Remotes: api.HubRemotes,
			Answer: func(id, answer, by string) error { _, err := api.Answer(id, answer, by); return err },
			Log:    func(l string) { _, _ = api.Append("log", "", map[string]string{"line": l}) }}
		spawn(func() { api.RunNotes(tctx, hub, 30*time.Second) })
		spawn(func() { api.RunRemoteNotes(tctx, hub, 30*time.Second) })
		spawn(func() { RunReport(tctx, hub, time.Hour) })
		spawn(func() { hub.Run(tctx) })
		api.Chat = NewChatRun(hub, own)
		spawn(func() { api.Chat.Watch(tctx, 5*time.Second) })
	}
	RaiseFileLimit()
	life, quit := context.WithCancel(ctx)
	defer quit()
	h := auto.Hooks{
		Quiet: o.quiet,
		Tap:   func(l string) { _, _ = api.Append("log", "", map[string]string{"line": l}) },
		Started: func(sv *auto.Server) (func(), error) {
			// The opt-in must not fall back to loopback silently: a container that asked for every
			// interface would run with a listener it cannot reach. Refuse the start instead.
			if ListenAllOn() && !o.writeInfo {
				return nil, fmt.Errorf("%s=1 is set, but this run does not write %s and cannot listen on every interface; unset %s or run smithy daemon", ListenAllEnv, InfoFile(), ListenAllEnv)
			}
			if len(conns) > 0 {
				sv.StopNotify()
			}
			// The container opt-in listens on every interface instead of loopback (the two would collide
			// on the port), so its TCP server is tcp; hs keeps the Unix socket either way.
			containers := ListenAllOn()
			var ln net.Listener
			var err error
			if containers {
				ln, err = ListenAll(port, tok)
			} else {
				ln, err = Listen(port)
			}
			if err != nil {
				if containers {
					return nil, err
				}
				return nil, fmt.Errorf("listen on 127.0.0.1:%d: %w", port, err)
			}
			api.ServeState = func() any { return sv.Heartbeat() }
			hs := &http.Server{Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}
			hs.RegisterOnShutdown(api.Hub().Close)
			tcp := hs
			if containers {
				tcp = &http.Server{Handler: api.ContainerHandler(), ReadHeaderTimeout: 10 * time.Second}
				tcp.RegisterOnShutdown(api.Hub().Close)
				_, _ = api.Append("log", "", map[string]string{"line": "daemon: also listening on " + ln.Addr().String() + " (plain HTTP, for the Docker host only; daemon token required on every route but hello)"})
			}
			go func() { _ = tcp.Serve(ln) }()
			go api.ForwardGitHub(api.Ctx, port)
			var rs *http.Server
			if addr := config.Get("daemon.listen", ""); addr != "" && o.writeInfo {
				if err := CheckRemoteListen(addr); err != nil {
					hs.Close()
					tcp.Close()
					return nil, err
				}
				rln, err := net.Listen("tcp", addr)
				if err != nil {
					hs.Close()
					tcp.Close()
					return nil, fmt.Errorf("daemon.listen %s: %w", addr, err)
				}
				rs = &http.Server{Handler: api.RemoteHandler(), ReadHeaderTimeout: 10 * time.Second}
				go func() { _ = rs.Serve(rln) }()
				_, _ = api.Append("log", "", map[string]string{"line": "daemon: also listening on " + rln.Addr().String() + " (bearer token or paired device only)"})
			}
			addr := ln.Addr().String()
			if containers {
				// Local clients (the CLI, bridge, doctor) dial loopback; a 0.0.0.0 Host would fail Authorize.
				_, p, _ := net.SplitHostPort(addr)
				addr = net.JoinHostPort("127.0.0.1", p)
			}
			info := Info{PID: os.Getpid(), PIDStart: auto.ProcStart(os.Getpid()), Addr: addr, Started: time.Now().UTC(), Log: os.Getenv("SMITHY_DAEMON_LOG"), Mode: string(o.life.Mode)}
			if o.life.Mode == Linger {
				info.Linger = o.life.Linger.String()
			}
			if o.writeInfo && SocketOn() {
				if uln, err := ListenUnix(SocketFile()); err != nil {
					_, _ = api.Append("log", "", map[string]string{"line": "daemon: " + err.Error()})
				} else {
					go func() { _ = hs.Serve(uln) }()
					info.Socket = uln.Addr().String()
				}
			}
			if o.writeInfo {
				if err := WriteInfo(info); err != nil {
					hs.Close()
					tcp.Close()
					return nil, err
				}
			}
			if o.writeInfo {
				if opts, on := TailnetFromConfig(); on {
					if err := api.StartTailnet(opts); err != nil {
						_, _ = api.Append("log", "", map[string]string{"line": "daemon: embedded tailnet node: " + err.Error()})
					}
				}
			}
			_, _ = api.Append("daemon_up", "", map[string]any{"pid": info.PID, "addr": info.Addr})
			api.Life = o.life
			api.Busy = func() bool {
				hb := sv.Heartbeat()
				return hb.SessionRunning() || api.WorkflowsRunning() || api.JobsRunning()
			}
			if o.life.Mode == Attached || o.life.Mode == Linger {
				if api.SchedulesEnabled() {
					_, _ = api.Append("log", "", map[string]string{"line": "daemon: " + ScheduleNote})
				}
				go api.WatchLife(life, lifeTick, func() {
					_, _ = api.Append("log", "", map[string]string{"line": fmt.Sprintf("daemon: %s with no clients and no running work; exiting", o.life)})
					quit()
				})
			}
			if o.ready != nil {
				o.ready(info)
			}
			return func() {
				_, _ = api.Append("daemon_down", "", map[string]any{"pid": info.PID})
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				api.StopTunnel()
				_ = hs.Shutdown(ctx)
				_ = tcp.Shutdown(ctx)
				api.StopTailnet()
				if rs != nil {
					_ = rs.Shutdown(ctx)
				}
				if !o.writeInfo {
					return
				}
				if cur, _ := ReadInfo(); cur != nil && cur.PID == info.PID {
					os.Remove(InfoFile())
				}
			}, nil
		},
	}
	return auto.ServeMainHooks(life, name, o.args, o.view, h)
}

// StartBackground starts `smithy daemon` detached (log in ~/.smithy/daemon.log) and returns its
// info once it listens, exiting on its own as life says.
func StartBackground(port int, life Lifecycle, serveArgs []string) (*Info, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(layout.Home(), "daemon.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return nil, err
	}
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer lf.Close()
	args := append(append([]string{"daemon", "--port", strconv.Itoa(port)}, life.Args()...), serveArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = lf, lf
	cmd.Env = append(os.Environ(), "SMITHY_DAEMON_LOG="+logPath)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	deadline := time.After(10 * time.Second)
	for {
		if i, _ := ReadInfo(); i != nil && i.PID == pid {
			return i, nil
		}
		select {
		case <-exited:
			if why := lastLogLine(logPath); why != "" {
				return nil, fmt.Errorf("the daemon exited before it listened: %s (log: %s)", why, logPath)
			}
			return nil, fmt.Errorf("the daemon exited before it listened; see %s", logPath)
		case <-deadline:
			return nil, fmt.Errorf("daemon pid %d did not listen within 10s; see %s", pid, logPath)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func attach(i *Info) int {
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy auto serve: token:", err)
		return 1
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	since, err := lastSeq(ctx, i.URL(), tok)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy auto serve:", err)
		return 1
	}
	fmt.Printf("attached to smithy daemon (pid %d, %s); Ctrl+C detaches, the daemon keeps running\n", i.PID, i.URL())
	if err := follow(ctx, i.URL(), tok, since, os.Stdout); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "smithy auto serve:", err)
		return 1
	}
	return 0
}

func lastSeq(ctx context.Context, base, tok string) (int64, error) {
	st, err := (&Client{Base: base, Token: tok}).State(ctx)
	return st.LastSeq, err
}

func follow(ctx context.Context, base, tok string, since int64, w io.Writer) error {
	ch := make(chan ClientMsg, 64)
	go (&Client{Base: base, Token: tok}).Follow(ctx, since, ch)
	for {
		select {
		case <-ctx.Done():
			return nil
		case m := <-ch:
			if m.Err != nil {
				fmt.Fprintln(w, "smithy auto serve: lost the daemon, retrying:", m.Err)
			}
			if m.Event == nil || m.Event.Kind != "log" {
				continue
			}
			var d struct {
				Line string `json:"line"`
			}
			if json.Unmarshal(m.Event.Data, &d) == nil {
				fmt.Fprintln(w, m.Event.Time.Local().Format("2006-01-02 15:04:05"), auto.Clean(d.Line))
			}
		}
	}
}
