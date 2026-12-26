package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/migrate"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/net/composio"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/net/tunnel"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/web"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

const (
	KindAsked    = "decision_asked"
	KindAnswered = "decision_answered"
	// KindRouted records that an answer reached its asker (or came from it), so it is never sent twice.
	KindRouted = "decision_routed"
)

// Server serves the API over one store.
type Server struct {
	taskHooks hookTokens
	// Connectors builds the chat connectors from the current config (nil: connect.FromConfig).
	Connectors func() ([]connect.Connector, error)
	// Chat, when set, is the running chat hub's channels (ChatRun); nil: a change needs a restart.
	Chat       *ChatRun
	pastes     pastes
	chatBuf    map[string]string    // a chat session's answer so far, sent when its turn ends
	pullLooked map[string]time.Time // when WakeDue last read a pull request
	st         *store.Store
	token      string
	allow      []string
	// AllowFrom, when set, is daemon.allow read now, so smithy remote on applies without a restart.
	AllowFrom func() []string
	// ID is this daemon's id (daemon.id), in hello so a client notices another daemon at its URL.
	ID string
	// StartUpdate, when set, replaces how POST /v1/update starts `smithy update` (tests).
	StartUpdate func() (string, error)
	log         func(string)
	started     time.Time
	life        events.LifeLog // GET /v1/usage/life, the log parsed once and then tailed
	// Tend, when set, is the PR tender GET /v1/tend reports.
	Tend *Tender
	// Links, when set, keeps each session's PR and issue links live (GET /v1/sessions/{id}/links).
	Links *Linker
	// Changes, when set, keeps each session's branch, uncommitted lines and open PRs live.
	Changes *Changes
	// Workflows, when set, is the scheduler behind /v1/workflows.
	Workflows *workflow.Scheduler
	// ServeState, when set, fills State.Serve (the auto loop's heartbeat).
	ServeState func() any
	// Route, when set, sends a won answer back to its asker (RouteBack); an error leaves it for Resume.
	Route func(Decision, Outcome) error
	// BenchDir is where bench runs are read from; empty: bench.Dir().
	BenchDir string
	// BenchRun, when set, replaces running `smithy <args>` for a web-started bench run (tests).
	BenchRun func(args []string) error
	// GoalMaxTurns and GoalMaxCost cap a goal's continued turns and USD; 0: the session.goal_* settings.
	GoalMaxTurns int
	GoalMaxCost  float64
	// Runners makes each session's runner; nil: DefaultRunner.
	Runners RunnerFor
	// Migrate is where the other harnesses keep their sessions; zero: their usual folders.
	Migrate migrate.Roots
	// Version is the daemon binary's version, reported in State so a client can warn on a mismatch.
	Version string
	// Origins are the page origins (daemon.origins) a detached client may call the API from.
	Origins []string
	// Ready, when set, replaces agent detection (tests).
	Ready func() []agents.Ready
	// StatsDemo serves GET /v1/stats from the demo world (smithy daemon --demo).
	StatsDemo bool
	// Doctor, when set, replaces running `smithy doctor` (tests).
	Doctor func(context.Context) []string
	// Models, when set, replaces model discovery (tests).
	Models func(ctx context.Context, agent string, refresh bool) models.List
	// SkillsInstall, when set, replaces running `smithy skills install` (tests).
	SkillsInstall func(ctx context.Context, harness string) (string, error)
	// AgentInstall, when set, replaces running an agent CLI's install command (tests).
	AgentInstall func(ctx context.Context, command string) (string, error)
	// Ctx is the daemon's lifetime (cancelled on shutdown) for background work like planning; nil: Background.
	Ctx context.Context
	// Pair hands out pairing codes and checks device tokens; nil: pairing is off.
	Pair *Pairing
	// Push keeps Web Push subscriptions and sends to them; nil: push is off.
	Push *Pusher
	// TrustedProxies (daemon.trusted_proxies) are the proxies whose X-Forwarded-For or
	// CF-Connecting-IP names the real client, for the pairing limits and last-seen addresses.
	// The container port also serves these peers (fromDockerHost).
	TrustedProxies []*net.IPNet
	uses           toolUses // how often each tool and skill was used, from the log
	apps           appSessions
	appCatalog     composio.Catalog
	routeFile      string // tests: the route table defaultGateways reads; empty: /proc/net/route
	// Cloudflared, when set, replaces running cloudflared for a quick tunnel to target (tests).
	Cloudflared func(ctx context.Context, target string) (*tunnel.Tunnel, error)
	cf          cfState
	// ComposioBase, when set, replaces Composio's addresses (tests).
	ComposioBase string
	// Whois, when set, replaces `tailscale whois` to verify a Tailscale-User-Login (tests).
	Whois func(ctx context.Context, ip string) (string, error)
	node  tailnetNode
	// Servers lists the saved servers the web switcher reaches through this daemon; nil: none.
	Servers func() ([]RemoteServer, error)
	// JobAfter is how long a `!cmd` runs in place before it moves to the background (negative:
	// never); 0: the shell.background_after setting.
	JobAfter time.Duration
	// ServersFile is servers.json: the web adds and removes servers there, and lists it when Servers is nil.
	ServersFile string
	// Reach names how another machine reaches this daemon (routes, id, name) for the join string
	// a pairing code comes with; nil or no routes: the code comes alone.
	Reach func(ctx context.Context) remote.Invite
	// Peers lists the Tailscale peers running smithy for the web's Add server; nil: none.
	Peers func(ctx context.Context) ([]remote.Found, error)
	// StoragePRs maps a repo's branches to their newest PR for Settings > Storage; nil: gh.
	StoragePRs func(repo string) (map[string]api.StoragePR, error)

	mu         sync.Mutex
	folders    map[string]bool // folders local TUIs registered (POST /v1/folders), under mu
	decisions  map[string]*Decision
	routed     map[string]bool
	installing atomic.Bool
	bench      benchRun
	lastSeq    int64
	scanned    int64
	own        map[int64]bool
	wake       chan struct{}
	sessions   map[string]*live
	sorted     []*Session // sortedLocked's order, kept across calls
	busKeys    map[string]string
	lastAgent  string
	lastModel  string
	starting   int
	waitStarts int
	waitq      []*live
	clients    atomic.Int64 // open event streams
	live       liveHub
	auth       authState
	hooks      hookState
	routes     routeCounts
	jobs       jobs
	taskRuns   taskRuns
	seen       atomic.Int64 // unix nanos of the last API request or stream end
	workEnd    atomic.Int64 // unix nanos running work last ended, for the exit rule
	// Life is when this daemon exits on its own (WatchLife); the zero value never does.
	Life   Lifecycle
	limits limitState
	// LimitProbes, when set, replaces the agent CLIs asked for their account limits (tests).
	LimitProbes map[string]LimitProbe
	// Busy, when set, reports running work besides sessions and planning (the loop, jobs, runs).
	Busy func() bool
	// HookBase is this daemon's loopback URL, which PTY turns post their status hooks to; empty: no hooks.
	HookBase string
	// Now, when set, replaces the clock for webhook timestamps (tests).
	Now func() time.Time
	// IdleAfter, when set, replaces the timer idle compaction waits on (tests).
	IdleAfter func(time.Duration) <-chan time.Time
}

// New loads the decisions recorded in st. log may be nil.
func New(st *store.Store, token string, allow []string, log func(string)) (*Server, error) {
	if token == "" {
		return nil, errors.New("daemon: empty token")
	}
	if log == nil {
		log = func(string) {} // a read may end after the store closed, and its line has nowhere to go
	}
	sv := &Server{st: st, token: token, allow: allow, log: log, started: time.Now(),
		decisions: map[string]*Decision{}, routed: map[string]bool{}, wake: make(chan struct{}), sessions: map[string]*live{}}
	sv.touch()
	last, err := st.LastSeq()
	if err != nil {
		return nil, err
	}
	if err := st.EachBut(0, notApplied, func(e store.Event) error {
		sv.apply(e)
		last = max(last, e.Seq)
		return nil
	}); err != nil {
		return nil, err
	}
	sv.lastSeq, sv.scanned = last, last
	sv.mu.Lock()
	sv.failOrphans()
	sv.mu.Unlock()
	return sv, nil
}

// notApplied are the kinds apply does nothing with, most of a long log: a start does not read them.
var notApplied = []string{KindSessionText, KindSessionDiff, KindSessionCache, KindSessionChanges, "event", "log"}

func (sv *Server) apply(e store.Event) {
	switch e.Kind {
	case KindAsked:
		var d Decision
		if json.Unmarshal(e.Data, &d) == nil && d.ID != "" {
			if _, ok := sv.decisions[d.ID]; !ok {
				d.Asked = e.Time
				sv.decisions[d.ID] = &d
			}
			// The session goes on counting from here: a question under an id that was answered before looks
			// answered to every client, and nobody is told of it.
			if n, ok := strings.CutPrefix(d.ID, "perm:"+e.Session+"/"); ok && sv.sessions[e.Session] != nil {
				k, _ := strconv.Atoi(n)
				sv.sessions[e.Session].asks = max(sv.sessions[e.Session].asks, k)
			}
		}
	case KindAnswered:
		var o Outcome
		if json.Unmarshal(e.Data, &o) == nil {
			if d := sv.decisions[o.ID]; d != nil && d.Outcome == nil {
				o.Won = false
				d.Outcome = &o
			}
		}
	case KindSessionLimits:
		sv.applyLimits(e.Data, e.Time)
	case KindSessionStarted, KindSessionStatus, KindSessionMessage, KindSessionUsage, KindSessionModel, KindSessionTool, KindSessionMail, KindSessionGoal, KindSessionWakes, KindSessionArchive, KindSessionCut, KindSessionLink, KindSessionLinks, KindSessionUnlink, KindSessionCompaction, KindSessionContext:
		sv.applySession(e)
	case KindRouted:
		var r struct{ ID string }
		if json.Unmarshal(e.Data, &r) == nil {
			sv.routed[r.ID] = true
		}
	}
}

// PickUp applies the session events other processes appended to the store since the last look
// (a spawned task's runner announces its session there), so they show live, and wakes every stream.
func (sv *Server) PickUp() error {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	changed := false
	err := sv.st.Each(sv.scanned, func(e store.Event) error {
		sv.scanned = e.Seq
		if sv.own[e.Seq] {
			delete(sv.own, e.Seq)
			return nil
		}
		if e.Kind == KindSessionStarted || e.Kind == KindSessionStatus {
			sv.apply(e)
		}
		sv.lastSeq, changed = max(sv.lastSeq, e.Seq), true
		return nil
	})
	if changed {
		close(sv.wake)
		sv.wake = make(chan struct{})
	}
	return err
}

// PickUpEvery runs PickUp every d until ctx ends.
func (sv *Server) PickUpEvery(ctx context.Context, d time.Duration) {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := sv.PickUp(); err != nil && sv.log != nil {
				sv.log("pick up events: " + err.Error())
			}
		}
	}
}

// Append writes one event and wakes every stream.
func (sv *Server) Append(kind, session string, data any) (int64, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.appendLocked(kind, session, data)
}

func (sv *Server) appendLocked(kind, session string, data any) (int64, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	seq, err := sv.st.Append(store.Event{Kind: kind, Session: session, Data: b})
	if err != nil {
		return 0, err
	}
	if sv.own == nil {
		sv.own = map[int64]bool{}
	}
	sv.own[seq] = true
	sv.lastSeq = max(sv.lastSeq, seq)
	close(sv.wake)
	sv.wake = make(chan struct{})
	return seq, nil
}

// Ask records a pending decision; asking an existing id again is a no-op.
func (sv *Server) Ask(id, question string, options []string) error {
	return sv.askDecision(Decision{ID: id, Question: question, Options: options})
}

// askDecision records d unless its id is already known.
func (sv *Server) askDecision(d Decision) error {
	id := d.ID
	if id == "" {
		return errors.New("daemon: decision id is empty")
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if _, ok := sv.decisions[id]; ok {
		return nil
	}
	d.Asked = time.Now().UTC()
	if _, err := sv.appendLocked(KindAsked, d.Session, d); err != nil {
		return err
	}
	sv.decisions[id] = &d
	return nil
}

// Answer records the first answer to id. Later answers get the recorded outcome with Won false.
// A won answer goes back to its asker through Route.
// FreeAnswer reports whether decision id takes an answer in the user's own words besides its
// options: only the ask tool's questions (ask:<key>) do.
func FreeAnswer(id string) bool { return strings.HasPrefix(id, "ask:") }

func (sv *Server) Answer(id, answer, by string) (Outcome, error) {
	if strings.HasPrefix(id, events.SecretPrefix) {
		return sv.answerSecret(id, answer, by)
	}
	sv.mu.Lock()
	o, err := sv.answerLocked(id, answer, by)
	var d Decision
	if err == nil && o.Won {
		d = *sv.decisions[id]
	}
	sv.mu.Unlock()
	if err == nil && o.Won {
		sv.route(d, o)
	}
	return o, err
}

func (sv *Server) answerLocked(id, answer, by string) (Outcome, error) {
	d := sv.decisions[id]
	if d == nil {
		return Outcome{}, errNotFound
	}
	if d.Outcome != nil {
		o := *d.Outcome
		o.Won = false
		return o, nil
	}
	if len(d.Options) > 0 && !d.Other && !FreeAnswer(id) && !picked(d, answer) {
		return Outcome{}, fmt.Errorf("%w: answer must be one of %s", errBadRequest, strings.Join(d.Options, ", "))
	}
	return sv.recordLocked(d, answer, by)
}

// recordLocked records answer as the outcome of the open decision d, whatever its options.
func (sv *Server) recordLocked(d *Decision, answer, by string) (Outcome, error) {
	o := Outcome{ID: d.ID, Answer: answer, By: by, At: time.Now().UTC()}
	if _, err := sv.appendLocked(KindAnswered, "", o); err != nil {
		return Outcome{}, err
	}
	d.Outcome = &o
	if l := sv.sessions[d.Session]; l != nil && l.cut && !sv.askedLocked(d.Session) {
		sv.setStatusLocked(d.Session, StatusFailed, cutDetail)
	}
	o.Won = true
	return o, nil
}

// askedLocked reports whether a question of the session is still open.
func (sv *Server) askedLocked(session string) bool {
	for _, d := range sv.decisions {
		if d.Session == session && d.Outcome == nil {
			return true
		}
	}
	return false
}

// route sends one answer back through Route and records it; a failure is retried by Resume.
func (sv *Server) route(d Decision, o Outcome) {
	if sv.Route == nil {
		return
	}
	if err := sv.Route(d, o); err != nil {
		if sv.log != nil {
			sv.log("route " + d.ID + ": " + err.Error())
		}
		return
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.markRoutedLocked(d.ID)
}

func (sv *Server) markRoutedLocked(id string) {
	if sv.routed[id] {
		return
	}
	if _, err := sv.appendLocked(KindRouted, "", map[string]string{"id": id}); err == nil {
		sv.routed[id] = true
	}
}

// Resume routes every answered decision whose answer never reached its asker (a crash or a
// failed Route between the answer and the hand-back).
func (sv *Server) Resume() error {
	sv.mu.Lock()
	var todo []Decision
	for id, d := range sv.decisions {
		if d.Outcome != nil && !sv.routed[id] && routable(id) {
			todo = append(todo, *d)
		}
	}
	sv.mu.Unlock()
	for _, d := range todo {
		sv.route(d, *d.Outcome)
	}
	return nil
}

// Pending lists unanswered decisions, oldest first.
func (sv *Server) Pending() []Decision {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	out := []Decision{}
	for _, d := range sv.decisions {
		if d.Outcome == nil {
			out = append(out, *d)
		}
	}
	slices.SortFunc(out, func(a, b Decision) int { return a.Asked.Compare(b.Asked) })
	return out
}

var (
	errNotFound   = errors.New("no such decision")
	errBadRequest = errors.New("bad request")
)

func (sv *Server) apiMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/state", sv.state)
	mux.HandleFunc("GET /v1/push/key", sv.pushKey)
	mux.HandleFunc("POST /v1/push/subscriptions", sv.pushSubscribe)
	mux.HandleFunc("DELETE /v1/push/subscriptions", sv.pushUnsubscribe)
	mux.HandleFunc("GET /v1/notices", sv.listNotices)
	mux.HandleFunc("POST /v1/notices/read", sv.readNotices)
	mux.HandleFunc("GET /v1/live", sv.liveSocket)
	mux.HandleFunc("POST /v1/live/ticket", sv.liveTicket)
	mux.HandleFunc("POST /v1/decisions", sv.decide)
	mux.HandleFunc("POST /v1/chat/input", sv.chatInput)
	mux.HandleFunc("GET /v1/decisions/{id...}", sv.decision)
	mux.HandleFunc("POST /v1/asks", sv.ask)
	mux.HandleFunc("GET /v1/guard", sv.guardView)
	mux.HandleFunc("POST /v1/guard/suggested", sv.guardAddSuggested)
	mux.HandleFunc("GET /v1/sessions", sv.listSessions)
	mux.HandleFunc("POST /v1/sessions", sv.startSession)
	mux.HandleFunc("GET /v1/sessions/{id}", sv.getSession)
	mux.HandleFunc("POST /v1/sessions/{id}/images", sv.saveSessionImage)
	mux.HandleFunc("GET /v1/sessions/{id}/image", sv.sessionImage)
	mux.HandleFunc("POST /v1/sessions/{id}/messages", sv.sendSession)
	mux.HandleFunc("POST /v1/sessions/{id}/stop", sv.stopSession)
	mux.HandleFunc("POST /v1/sessions/{id}/fork", sv.forkSession)
	mux.HandleFunc("POST /v1/sessions/{id}/cut", sv.cutSession)
	mux.HandleFunc("POST /v1/sessions/{id}/compact", sv.compactSession)
	mux.HandleFunc("POST /v1/sessions/{id}/btw", sv.btw)
	mux.HandleFunc("POST /v1/sessions/{id}/handoff", sv.handoff)
	mux.HandleFunc("GET /v1/migrate/sessions", sv.listImportable)
	mux.HandleFunc("POST /v1/migrate/import", sv.importSession)
	mux.HandleFunc("GET /v1/sessions/{id}/context", sv.getSessionContext)
	sv.filesRoutes(mux)
	sv.prRoutes(mux)
	sv.commitRoutes(mux)
	mux.HandleFunc("PUT /v1/sessions/{id}/model", sv.setSessionModel)
	mux.HandleFunc("GET /v1/sessions/{id}/links", sv.getLinks)
	mux.HandleFunc("POST /v1/sessions/{id}/links", sv.addLink)
	mux.HandleFunc("DELETE /v1/sessions/{id}/links", sv.removeLink)
	mux.HandleFunc("GET /v1/links", sv.projectWork)
	mux.HandleFunc("GET /v1/sessions/{id}/mail", sv.sessionMail)
	mux.HandleFunc("POST /v1/bus/send", sv.busSend)
	mux.HandleFunc("GET /v1/bus/inbox", sv.busInbox)
	mux.HandleFunc("POST /v1/bus/start", sv.busStart)
	mux.HandleFunc("POST /v1/bus/task", sv.busTaskRun)
	mux.HandleFunc("POST /v1/bus/model", busTool(sv.NameModel))
	mux.HandleFunc("POST /v1/bus/merge", busTool(sv.MergePR))
	mux.HandleFunc("POST /v1/bus/issue", busTool(sv.MakeIssue))
	mux.HandleFunc("POST /v1/bus/routine", busTool(sv.Routine))
	mux.HandleFunc("POST /v1/bus/wake", busTool(sv.Wake))
	mux.HandleFunc("POST /v1/bus/bot", busTool(sv.Bot))
	mux.HandleFunc("POST /v1/bus/person", busTool(sv.Person))
	mux.HandleFunc("POST /v1/bus/apps", busTool(sv.UseApps))
	mux.HandleFunc("GET /v1/bus/task/{id}", sv.busTaskOutput)
	mux.HandleFunc("PUT /v1/sessions/{id}/goal", sv.setSessionGoal)
	mux.HandleFunc("DELETE /v1/sessions/{id}/wakes/{wake}", sv.cancelWake)
	mux.HandleFunc("PUT /v1/sessions/{id}/archive", sv.archiveSession)
	mux.HandleFunc("GET /v1/projects", sv.listProjects)
	mux.HandleFunc("POST /v1/projects", sv.addProject)
	mux.HandleFunc("DELETE /v1/projects", sv.removeProject)
	mux.HandleFunc("GET /v1/fs", sv.browse)
	mux.HandleFunc("GET /v1/setup", sv.setup)
	mux.HandleFunc("PUT /v1/setup/default", sv.setDefault)
	mux.HandleFunc("PUT /v1/setup/kit", sv.setKit)
	mux.HandleFunc("POST /v1/setup/skills/install", sv.installSkills)
	mux.HandleFunc("POST /v1/setup/agents/install", sv.installAgent)
	mux.HandleFunc("GET /v1/agents/{id}/models", sv.agentModels)
	mux.HandleFunc("GET /v1/agents/{id}/version", sv.agentVersion)
	mux.HandleFunc("GET /v1/bench", sv.benchRuns)
	mux.HandleFunc("GET /v1/mcp/{name}/tools", sv.externalMCPTools)
	mux.HandleFunc("GET /v1/mcp", sv.listMCPSettings)
	mux.HandleFunc("PUT /v1/mcp", sv.changeMCP)
	mux.HandleFunc("GET /v1/tools", sv.listTools)
	mux.HandleFunc("GET /v1/skills", sv.listSkills)
	mux.HandleFunc("GET /v1/skills/{name}", sv.readSkill)
	mux.HandleFunc("PUT /v1/skills/{name}", sv.changeSkill)
	mux.HandleFunc("GET /v1/apps", sv.listApps)
	mux.HandleFunc("GET /v1/apps/find", sv.findApps)
	mux.HandleFunc("PUT /v1/apps/{app}", sv.changeApp)
	mux.HandleFunc("DELETE /v1/apps/{app}", sv.disconnectApp)
	mux.HandleFunc("POST /v1/apps/{app}/connect", sv.connectApp)
	mux.HandleFunc("GET /v1/apps/{app}/connect/{account}", sv.appConnected)
	mux.HandleFunc("GET /v1/settings", sv.listSettings)
	mux.HandleFunc("GET /v1/bots", sv.listBots)
	mux.HandleFunc("PUT /v1/bots/{name}", sv.putBot)
	mux.HandleFunc("DELETE /v1/bots/{name}", sv.deleteBot)
	mux.HandleFunc("GET /v1/connect/channels", sv.listChannels)
	mux.HandleFunc("POST /v1/connect/channels", sv.saveChannel)
	mux.HandleFunc("DELETE /v1/connect/channels", sv.removeChannel)
	mux.HandleFunc("PUT /v1/connect/bots/{app}/{bot}", sv.saveBot)
	mux.HandleFunc("DELETE /v1/connect/bots/{app}/{bot}", sv.removeBot)
	mux.HandleFunc("POST /v1/connect/test", sv.connectTest)
	mux.HandleFunc("PUT /v1/settings/{key}", sv.putSetting)
	mux.HandleFunc("DELETE /v1/settings/{key}", sv.deleteSetting)
	mux.HandleFunc("GET /v1/roster", sv.getRoster)
	mux.HandleFunc("PUT /v1/roster", sv.putRoster)
	mux.HandleFunc("PUT /v1/keys/{service}", sv.putKey)
	mux.HandleFunc("DELETE /v1/keys/{service}", sv.deleteKey)
	mux.HandleFunc("POST /v1/providers/{name}/test", sv.testProvider)
	mux.HandleFunc("PUT /v1/serve", sv.putServe)
	mux.HandleFunc("GET /v1/doctor", sv.doctor)
	mux.HandleFunc("GET /v1/usage", sv.tokenUsage)
	mux.HandleFunc("GET /v1/usage/life", sv.lifeUsage)
	mux.HandleFunc("GET /v1/usage/budget", sv.budget)
	mux.HandleFunc("GET /v1/usage/limits", sv.usageLimits)
	mux.HandleFunc("GET /v1/stats", sv.forgeStats)
	mux.HandleFunc("GET /v1/tend", sv.tendView)
	mux.HandleFunc("PUT /v1/tend", sv.putTend)
	mux.HandleFunc("GET /v1/services", sv.getServices)
	mux.HandleFunc("PUT /v1/auto", sv.putAuto)
	mux.HandleFunc("GET /v1/workflows", sv.listWorkflows)
	mux.HandleFunc("GET /v1/workflows/{name}", sv.getWorkflow)
	mux.HandleFunc("PUT /v1/workflows/{name}", sv.saveWorkflow)
	mux.HandleFunc("DELETE /v1/workflows/{name}", sv.removeWorkflow)
	mux.HandleFunc("POST /v1/workflows/validate", sv.validateWorkflow)
	mux.HandleFunc("POST /v1/workflows/examples", sv.workflowExamples)
	mux.HandleFunc("POST /v1/workflows/{name}/run", sv.runWorkflow)
	mux.HandleFunc("GET /v1/schedules", sv.listSchedules)
	mux.HandleFunc("POST /v1/schedules", sv.addSchedule)
	mux.HandleFunc("GET /v1/schedules/{name}", sv.getSchedule)
	mux.HandleFunc("DELETE /v1/schedules/{name}", sv.removeSchedule)
	mux.HandleFunc("POST /v1/schedules/{name}/{op}", sv.setSchedule)
	mux.HandleFunc("GET /v1/cron", sv.listCron)
	mux.HandleFunc("POST /v1/run", sv.runNow)
	mux.HandleFunc("PUT /v1/cron/{name}", sv.saveCron)
	mux.HandleFunc("POST /v1/cron/{name}/run", sv.runCron)
	mux.HandleFunc("GET /v1/bench/compare", sv.benchCompare)
	mux.HandleFunc("POST /v1/bench/run", sv.benchStart)
	mux.HandleFunc("GET /v1/bench/status", sv.benchStatus)
	mux.HandleFunc("GET /v1/tasks", sv.listTasks)
	mux.HandleFunc("GET /v1/plans", sv.listPlans)
	mux.HandleFunc("GET /v1/plans/{repo}/{plan}", sv.getPlan)
	mux.HandleFunc("GET /v1/plans/{repo}/{plan}/{file}", sv.getPlanFile)
	mux.HandleFunc("GET /v1/memory", sv.listMemory)
	mux.HandleFunc("POST /v1/memory", sv.addMemory)
	mux.HandleFunc("GET /v1/memory/export", sv.exportMemory)
	mux.HandleFunc("POST /v1/memory/import", sv.importMemory)
	mux.HandleFunc("PUT /v1/memory/{id}", sv.editMemory)
	mux.HandleFunc("DELETE /v1/memory/{id}", sv.forgetMemory)
	mux.HandleFunc("POST /v1/memory/{id}/{op}", sv.decideMemory)
	mux.HandleFunc("PUT /v1/tasks/status", sv.moveTask)
	mux.HandleFunc("GET /v1/storage", sv.storageReport)
	mux.HandleFunc("POST /v1/storage/clean", sv.storageClean)
	mux.HandleFunc("GET /v1/storage/worktrees", sv.storageWorktrees)
	mux.HandleFunc("POST /v1/storage/worktrees/remove", sv.removeWorktree)
	return mux
}

// public answers the routes that need no auth: hello and redeeming a pairing code.
func (sv *Server) public(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.Method == "GET" && r.URL.Path == "/v1/hello":
		h := map[string]any{"smithy": true, "version": sv.Version}
		if sv.ID != "" {
			h["id"] = sv.ID
		}
		writeJSON(w, 200, h)
	case r.Method == "POST" && r.URL.Path == "/v1/pair":
		sv.redeem(w, r)
	case r.Method == "POST" && r.URL.Path == "/v1/hooks/github":
		sv.githubHook(w, r)
	case r.Method == "POST" && r.URL.Path == "/v1/hooks/linear":
		sv.linearHook(w, r)
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/v1/hooks/") && !strings.HasPrefix(r.URL.Path, "/v1/hooks/schedules/"):
		sv.taskHook(w, r, strings.TrimPrefix(r.URL.Path, "/v1/hooks/"))
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/v1/hooks/schedules/"):
		sv.scheduleHook(w, r, strings.TrimPrefix(r.URL.Path, "/v1/hooks/schedules/"))
	default:
		return false
	}
	return true
}

// Handler is the loopback API, every route but the public ones behind Authorize.
func (sv *Server) Handler() http.Handler {
	mux := sv.apiMux()
	mux.HandleFunc("POST /v1/pair/code", sv.pairCode)
	mux.HandleFunc("GET /v1/metrics", sv.metrics)
	mux.HandleFunc("GET /v1/servers", sv.listServers)
	mux.HandleFunc("POST /v1/servers", sv.addServer)
	mux.HandleFunc("DELETE /v1/servers/{name}", sv.removeServer)
	mux.HandleFunc("PATCH /v1/servers/{name}", sv.editServer)
	mux.HandleFunc("GET /v1/peers", sv.listPeers)
	mux.HandleFunc("POST /v1/sessions/{id}/shell", sv.sessionShell)
	mux.HandleFunc("GET /v1/jobs", sv.listJobs)
	mux.HandleFunc("GET /v1/jobs/{id}", sv.getJob)
	mux.HandleFunc("POST /v1/jobs/{id}/stop", sv.stopJob)
	mux.HandleFunc("POST /v1/sessions/{id}/suggestion", sv.runSuggestion)
	mux.HandleFunc("POST /v1/images", sv.saveImage)
	mux.HandleFunc("/v1/servers/{name}/{rest...}", sv.proxyServer)
	mux.HandleFunc("GET /v1/devices", sv.listDevices)
	mux.HandleFunc("DELETE /v1/devices/{id}", sv.revokeDevice)
	mux.HandleFunc("/v1/remote/tailnet", sv.tailnetAPI)
	mux.HandleFunc("GET /v1/remote/cloudflare", sv.cloudflareStatus)
	mux.HandleFunc("POST /v1/remote/cloudflare", sv.cloudflareOn)
	mux.HandleFunc("DELETE /v1/remote/cloudflare", sv.cloudflareOff)
	mux.HandleFunc("POST /v1/update", sv.updateDaemon)
	return sv.guarded(mux, false)
}

// ContainerHandler is the SMITHY_DAEMON_LISTEN_ALL listener, the one a container's published port
// reaches. It is plain HTTP, so it serves only the Docker host itself (fromDockerHost) and refuses
// anything else on every route, hello included: a client that checks a server asks hello first, and
// without an answer it never sends a token. Every /v1 route but GET /v1/hello needs the daemon token
// with a loopback Host, checked as on the loopback listener (Authorize), or on the live channel a ticket
// that was asked for with it, since a browser cannot send the token there. The one exception is a true CORS preflight from a listed
// origin (answersPreflight), which cors answers without reaching any route. Paired devices and
// Tailscale logins are refused here: only the daemon token passes, and that includes the pairing and
// webhook routes, which the loopback listener serves without it. The web shell's files carry no
// secret and stay as they are on loopback (ShellAllowed). POST /v1/update is refused here even with
// the token: replacing the host's binary is for the host, not for a container.
func (sv *Server) ContainerHandler() http.Handler {
	h := sv.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sv.fromDockerHost(r) {
			http.Error(w, offHostText, http.StatusForbidden)
			return
		}
		p := r.URL.Path
		if p == "/v1/update" {
			http.Error(w, "update the daemon from the host, not through the container port", http.StatusForbidden)
			return
		}
		open := (r.Method == http.MethodGet && p == "/v1/hello") || sv.answersPreflight(r)
		if (p == "/v1" || strings.HasPrefix(p, "/v1/")) && !open {
			if _, ok := Authorize(r, sv.token); !ok && !sv.tokenTicket(r) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="smithy"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// RemoteHandler is the daemon.listen API: a paired device's bearer token (never the daemon's) on
// every route but hello and pair, whatever the Host, and the Tailscale login header is ignored
// (anyone on the network could send it). Codes are minted only on the loopback listener.
func (sv *Server) RemoteHandler() http.Handler { return sv.guarded(sv.apiMux(), true) }

// guarded serves the web shell and, behind authenticate, the API: a read-only device gets reads
// only.
func (sv *Server) guarded(mux *http.ServeMux, remote bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" && !strings.HasPrefix(r.URL.Path, "/v1/") {
			if !remote && !ShellAllowed(r) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			web.Handler().ServeHTTP(w, r)
			return
		}
		r, done := sv.cors(w, r)
		if done || sv.public(w, r) || sv.versionRefused(w, r) {
			return
		}
		c, ok := sv.authenticate(r, remote)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="smithy"`)
			http.Error(w, unauthorizedText(r), http.StatusUnauthorized)
			return
		}
		if readOnlyRefused(w, r, c) {
			return
		}
		r.Header.Set("X-Smithy-Who", c.who)
		r.Header.Set("X-Smithy-Scope", c.scope)
		r.Header.Set("X-Smithy-Device", c.device)
		sv.touch()
		sv.counted(mux, w, r)
	})
}

// allowed is daemon.allow: read now when AllowFrom is set, else as it was at start.
func (sv *Server) allowed() []string {
	if sv.AllowFrom != nil {
		return sv.AllowFrom()
	}
	return sv.allow
}

// unauthorizedText says why a request through tailscale serve was refused.
func unauthorizedText(r *http.Request) string {
	login := strings.ToLower(strings.TrimSpace(r.Header.Get(LoginHeader)))
	if _, tailnet := hostKind(r); tailnet && login != "" && r.Header.Get("Authorization") == "" {
		return "unauthorized: the Tailscale login " + login + " is not in this daemon's daemon.allow; its owner runs smithy remote on (which offers their own login) or smithy config set daemon.allow " + login + ", or pairs this device: smithy join with the string smithy remote on prints"
	}
	return "unauthorized"
}

// pairCode is POST /v1/pair/code: a one-time code, for the daemon token holder only.
func (sv *Server) pairCode(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Smithy-Who") != "local" {
		writeJSON(w, 403, map[string]string{"error": "only the daemon token on this machine can make pairing codes"})
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if sv.Pair == nil {
		writeJSON(w, 503, map[string]string{"error": "pairing is off"})
		return
	}
	var b struct{ Scope string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	if b.Scope == "" {
		b.Scope = ScopeRW
	}
	if b.Scope != ScopeRW && b.Scope != ScopeRO {
		writeJSON(w, 400, map[string]string{"error": "scope is rw or ro"})
		return
	}
	c, exp := sv.Pair.NewScopedCode(b.Scope)
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: " + b.Scope + " pairing code made, valid until " + exp.Local().Format("15:04:05")})
	w.Header().Set("Cache-Control", "no-store")
	out := map[string]any{"code": c, "expires": exp, "scope": b.Scope}
	if js, q := sv.joinFor(r.Context(), c); js != "" {
		out["join"], out["qr"] = js, q
	}
	writeJSON(w, 200, out)
}

// redeem is POST /v1/pair {code, name}: trades a code for a device token.
func (sv *Server) redeem(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var b struct{ Code, Name string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	if sv.Pair == nil {
		writeJSON(w, 403, map[string]string{"error": "pairing is off"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	tok, err := sv.Pair.RedeemFrom(sv.clientAddr(r), b.Code, b.Name)
	if locked, ok := errors.AsType[*LockedError](err); ok {
		w.Header().Set("Retry-After", retryAfter(locked.RetryAfter))
		writeJSON(w, 429, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, 403, map[string]string{"error": err.Error()})
		return
	}
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: paired device " + strings.TrimSpace(b.Name)})
	writeJSON(w, 200, map[string]string{"token": tok, "version": sv.Version})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (sv *Server) state(w http.ResponseWriter, r *http.Request) {
	sv.mu.Lock()
	last := sv.lastSeq
	sv.mu.Unlock()
	st := State{PID: os.Getpid(), Started: sv.started, LastSeq: last, Pending: sv.Pending(), Version: sv.Version, API: APIVersion}
	if sv.ServeState != nil {
		st.Serve = sv.ServeState()
	}
	st.Mode, st.Service = string(sv.Life.Mode), os.Getenv(ServiceEnv) != ""
	if sv.Life.Mode == Linger {
		st.Linger = ShortDur(sv.Life.Linger)
	}
	st.Working = sv.working()
	st.Sessions = sv.SessionSlots()
	if at := sv.exitAt(st.Working); !at.IsZero() {
		at = at.UTC()
		st.ExitAt = &at
	}
	writeJSON(w, 200, st)
}

// sameOrigin refuses a request a browser could forge from another site: the body must be JSON
// (not a simple form or text post), the fetch not cross-site and any Origin the daemon's own host
// or one listed in daemon.origins.
// A body-less DELETE needs no Content-Type: DELETE is never a CORS simple request, so a browser
// preflights it cross-site, and the Sec-Fetch-Site and Origin checks below still apply.
func sameOrigin(r *http.Request) (int, string) {
	bodyless := r.Method == http.MethodDelete && r.ContentLength == 0
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" && !bodyless {
		return 415, "Content-Type must be application/json"
	}
	if allowedOrigin(r) {
		return 0, ""
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return 403, "cross-site request"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return 403, "foreign origin"
		}
	}
	return 0, ""
}

// MaxDecisionWait caps GET /v1/decisions/{id}?wait=.
const MaxDecisionWait = time.Minute

// decision is GET /v1/decisions/{id}: one decision with its outcome once answered. With
// ?wait=<duration> (at most MaxDecisionWait) it holds the reply until the decision is answered
// or the wait ends, so an asker waits on the answer instead of polling.
func (sv *Server) decision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wait, _ := time.ParseDuration(r.URL.Query().Get("wait"))
	timer := time.NewTimer(min(max(wait, 0), MaxDecisionWait))
	defer timer.Stop()
	for {
		sv.mu.Lock()
		d := sv.decisions[id]
		var out Decision
		if d != nil {
			out = *d
		}
		wake := sv.wake
		sv.mu.Unlock()
		if d == nil {
			writeJSON(w, 404, map[string]string{"error": errNotFound.Error()})
			return
		}
		if out.Outcome != nil || wait <= 0 {
			writeJSON(w, 200, out)
			return
		}
		select {
		case <-wake:
		case <-timer.C:
			wait = 0
		case <-r.Context().Done():
			return
		}
	}
}

// ask is POST /v1/asks: smithy mcp's ask tool records a warden decision (decide:<batch>/<item>/<key>),
// or a plain chat question outside warden (ask:<key>), here, so its answer comes only from the daemon's own record, never from a file the worker can write.
func (sv *Server) ask(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		ID        string         `json:"id"`
		Question  string         `json:"question"`
		Options   []string       `json:"options"`
		Previews  []string       `json:"previews"`
		Topic     string         `json:"topic"`
		Multi     bool           `json:"multi"`
		Session   string         `json:"session"`
		Questions []api.Question `json:"questions"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req)
	if err == nil && len(req.Questions) > 0 {
		if !questionsFit(req.Questions) {
			writeJSON(w, 400, map[string]string{"error": "questions: 1 to 4, each with a question, at most 6 options and one preview per option"})
			return
		}
		q := req.Questions[0]
		req.Question, req.Options, req.Previews, req.Topic = q.Question, q.Options, q.Previews, q.Topic
	}
	if err != nil || req.Question == "" || len(req.Options) > 6 || len(req.Previews) > len(req.Options) || !previewsFit(req.Previews) {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"id\":…,\"question\":…,\"options\":[…]}"})
		return
	}
	if mode, key, ok := modeOf(req.ID); ok && cardID(key) {
		if err := sv.askMode(mode, req.ID, req.Session); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"id": req.ID})
		return
	}
	parts := strings.Split(strings.TrimPrefix(req.ID, "decide:"), "/")
	guardID := strings.HasPrefix(req.ID, "guard:") && cardID(strings.TrimPrefix(req.ID, "guard:"))
	chatID := strings.HasPrefix(req.ID, "ask:") && cardID(strings.TrimPrefix(req.ID, "ask:"))
	if !guardID && !chatID && (!strings.HasPrefix(req.ID, "decide:") || len(parts) != 3 || !cardID(parts[0]) || !cardID(parts[1]) || !cardID(parts[2])) {
		writeJSON(w, 400, map[string]string{"error": "id must be decide:<batch>/<item>/<key>, guard:<key> or ask:<key>"})
		return
	}
	opts := make([]string, 0, len(req.Options))
	for _, o := range req.Options {
		opts = append(opts, line1(o, 200))
	}
	d := Decision{ID: req.ID, Question: line1(req.Question, 500), Options: opts, Topic: line1(req.Topic, 40), Multi: req.Multi && len(opts) > 1, Other: !guardID}
	d.Previews = cleanPreviews(req.Previews)
	if strings.HasPrefix(req.Session, sessionIDPrefix) && cardID(req.Session) {
		d.Session = req.Session
	}
	if len(req.Questions) > 1 {
		for _, q := range req.Questions {
			opts := make([]string, 0, len(q.Options))
			for _, o := range q.Options {
				opts = append(opts, line1(o, 200))
			}
			d.Questions = append(d.Questions, api.Question{Question: line1(q.Question, 500), Topic: line1(q.Topic, 40), Options: opts, Previews: cleanPreviews(q.Previews), Other: q.Other || !guardID})
		}
	}
	if err := sv.askDecision(d); err != nil {
		writeJSON(w, 500, map[string]string{"error": "store failed"})
		return
	}
	writeJSON(w, 200, map[string]string{"id": req.ID})
}

// cleanPreviews drops control characters (but newlines and tabs) from option previews, and
// gives nil when none has text.
func cleanPreviews(ps []string) []string {
	any := false
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = strings.Map(func(r rune) rune {
			if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f {
				return -1
			}
			return r
		}, p)
		any = any || strings.TrimSpace(out[i]) != ""
	}
	if !any {
		return nil
	}
	return out
}

// questionsFit checks a stepped ask: 1 to api.QuestionsMax questions, each with text, at most 6
// options and no more previews than options, each within api.PreviewMax.
func questionsFit(qs []api.Question) bool {
	if len(qs) > api.QuestionsMax {
		return false
	}
	for _, q := range qs {
		if strings.TrimSpace(q.Question) == "" || len(q.Options) > 6 || len(q.Previews) > len(q.Options) || !previewsFit(q.Previews) {
			return false
		}
	}
	return true
}

// previewsFit reports whether every option preview is within api.PreviewMax bytes.
func previewsFit(ps []string) bool {
	for _, p := range ps {
		if len(p) > api.PreviewMax {
			return false
		}
	}
	return true
}

func (sv *Server) decide(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		ID     string `json:"id"`
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || req.ID == "" || req.Answer == "" {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"id\":…,\"answer\":…}"})
		return
	}
	if strings.HasPrefix(req.ID, events.SecretPrefix) && req.Answer != "deny" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": secretByAPI(req.ID)})
		return
	}
	o, err := sv.Answer(req.ID, req.Answer, r.Header.Get("X-Smithy-Who"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": err.Error()})
	case errors.Is(err, errBadRequest):
		writeJSON(w, 400, map[string]string{"error": err.Error()})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": "store failed"})
	case o.Won:
		writeJSON(w, 200, o)
	default:
		writeJSON(w, 409, o)
	}
}

// picked reports whether answer is one of d's options, or for a multi-select decision a ", "
// list of them.
func picked(d *Decision, answer string) bool {
	if slices.Contains(d.Options, answer) {
		return true
	}
	if !d.Multi {
		return false
	}
	for _, a := range strings.Split(answer, ", ") {
		if !slices.Contains(d.Options, a) {
			return false
		}
	}
	return true
}
