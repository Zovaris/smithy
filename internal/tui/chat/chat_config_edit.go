//go:build harness

package chat

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/internal/agents"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/roles"
)

// advGroups are the topics the Advanced settings sit under, in order, by key prefix.
var advGroups = []struct {
	name     string
	prefixes []string
}{
	{"Batches", []string{"tasks.", "git.", "warden.", "route.", "stack.", "ask."}},
	{"Watch", []string{"watch."}},
	{"Guard", []string{"guard."}},
	{"Decisions", []string{"decide."}},
	{"Sandbox", []string{"auto.sandbox"}},
	{"Serve", []string{"auto.", "pool."}},
	{"Daemon", []string{"daemon.", "webhooks.", "schedule."}},
	{"Model roles", []string{"roles."}},
	{"Sessions", []string{"session.", "shell.", "btw."}},
	{"Agent", []string{"agent.", "kit.", "models."}},
	{"Chat apps", []string{"connect.", "notify."}},
	{"Board and Linear", []string{"board.", "linear."}},
	{"Look", []string{"ui."}},
}

// advGroup is the topic an Advanced setting is listed under; "Other" for an unknown prefix.
func advGroup(k string) string {
	for _, g := range advGroups {
		for _, p := range g.prefixes {
			if strings.HasPrefix(k, p) {
				return g.name
			}
		}
	}
	return "Other"
}

// advLabels name the Advanced settings so they read without the config key.
var advLabels = map[string]string{
	"tasks.location": "Task lists live in", "tasks.commit": "Commit specs and tasks", "tasks.ignore": "Keep uncommitted tasks out by",
	"git.branch": "Branch name template", "git.worktree": "Worktree path template",
	"warden.merge": "Merging green batch PRs", "warden.cleanup": "Cleanup after a batch", "warden.max": "Parallel workers at most",
	"warden.mode": "Batch check speed", "warden.stuck_minutes": "Worker stuck after (min)", "warden.worker_model": "Worker model",
	"route.domain": "Product nouns that are not risk", "stack.test": "Test command", "ask.timeout": "Wait for your answer (min)",
	"watch.events": "Events that wake a waiting agent", "watch.every": "Poll GitHub every (s)", "watch.max": "Give up waiting after (min)",
	"shell.background_after": "Move a !cmd to the background after",
	"guard.enabled":          "Dangerous-command guard", "guard.block": "Also block (regexes)", "guard.allow": "Never block (regexes)",
	"guard.fetch_block": "Ask before fetching from", "guard.fetch_allow": "Fetch without asking from",
	"decide.url": "Decision model endpoint", "decide.model": "Decision model", "decide.key_env": "Decision key variable",
	"decide.enabled": "Decision model on", "decide.timeout": "Decision call timeout (ms)",
	"auto.sources": "Serve takes issues from", "auto.mode": "Serve takes which issues", "auto.label": "Label that opts an issue in",
	"auto.model_prefix": "Label prefix for the model tier", "auto.speed_prefix": "Label prefix for the speed",
	"auto.retry_stronger": "Retry blocked issues on a stronger model", "auto.hours": "Serve launches only between",
	"auto.every": "Serve polls each source every (s)", "auto.paused": "Serve paused", "pool.order": "Pool tries harnesses in order",
	"auto.session_hours": "Orchestrator session ends after (h)", "auto.merge": "Auto batches merge",
	"auto.sandbox": "Unattended workers' sandbox", "auto.sandbox_domains": "Sandbox may also reach",
	"auto.sandbox_weaker_net": "Sandbox lets Go CLIs verify TLS",
	"daemon.port":             "Daemon port on this machine", "daemon.listen": "Daemon Tailscale address",
	"webhooks.github_forward": "Forward GitHub webhooks for", "webhooks.github_events": "GitHub webhook events", "daemon.allow": "Tailscale logins allowed",
	"roles.main": "New sessions run on (role chain)", "roles.cheap": "Cheap workers run on (role chain)", "roles.strong": "Strong workers run on (role chain)",
	"roles.decisions": "Decisions are settled by (role chain)", "roles.btw": "Side questions run on (role chain)",
	"session.agent": "New sessions start with agent", "btw.model": "Side questions (/btw) run on", "session.model": "New sessions start with model",
	"schedule.grace": "Missed runs still start within (min)", "session.goal_max_turns": "Goal stops after (turns)", "session.goal_max_cost": "Goal stops after spending ($)",
	"session.auto_compact": "Automatically compact context", "session.auto_compact_percent": "Compact context at (%)",
	"kit.skills":              "Skills given to every agent",
	"connect.telegram.notify": "Telegram alerts channel", "connect.telegram.chat": "Telegram chat channel",
	"connect.telegram.kinds": "Telegram sends these kinds", "connect.telegram.users": "Telegram users who may answer",
	"connect.slack.notify": "Slack alerts channel", "connect.slack.chat": "Slack chat channel", "connect.slack.channel": "Slack channel to post in",
	"connect.slack.kinds": "Slack sends these kinds", "connect.slack.users": "Slack users who may answer",
	"connect.discord.notify": "Discord alerts channel", "connect.discord.chat": "Discord chat channel", "connect.discord.channel": "Discord channel to post in",
	"connect.discord.users": "Discord users who may answer", "connect.discord.kinds": "Discord sends these kinds",
	"board.linear_sync": "Board pulls from Linear", "linear.key_env": "Linear key variable", "linear.team": "Linear teams",
	"linear.project": "Linear projects", "linear.milestone": "Linear milestone", "linear.cycle": "Linear cycle",
	"linear.initiative": "Linear initiative", "linear.states": "Linear states that count as new work",
}

// notifyKinds are the notification kinds a chat app can send.
var notifyKinds = []string{"pr_ready", "blocked", "stuck", "decision", "orchestrator_failed", "serve_down", "cap_reached", "limited"}

// listChoices are the values a comma-list setting picks from; nil when any text goes.
func listChoices(r api.SettingRow) []string {
	switch {
	case r.Key == "notify.kinds" || strings.HasPrefix(r.Key, "connect.") && strings.HasSuffix(r.Key, ".kinds"):
		return notifyKinds
	case r.Key == "watch.events":
		return []string{"checks", "merged", "closed", "conflict", "review", "comment", "push", "new", "updated"}
	case r.Key == "tend.watch":
		return []string{"prs", "issues", "actions", "base", "alerts", "all"}
	case r.Key == "auto.sources":
		return []string{"github", "linear", "board"}
	case r.Key == "linear.states":
		return []string{"triage", "backlog", "unstarted", "started"}
	case r.Key == "pool.order":
		return agents.CLIs
	}
	return nil
}

// cfgEditor is the inline editor open under a /config row: a picker for a fixed set, checkboxes
// for a comma list, a role's chain (primary first, then fallbacks, then the add row) or a text
// field; kind model opens the model picker instead.
type cfgEditor struct {
	key, kind string // kind: pick, multi, chain, model or text
	opts      []string
	sel       int
	on        map[string]bool
	text      string
}

// editorFor is the editor enter opens on r.
func editorFor(r api.SettingRow) *cfgEditor {
	val := cmp.Or(r.Value, r.Default)
	if strings.HasPrefix(r.Key, "roles.") {
		e := &cfgEditor{key: r.Key, kind: "chain"}
		if c, err := roles.ParseChain(val); err == nil {
			for _, x := range c {
				e.opts = append(e.opts, x.String())
			}
		}
		return e
	}
	if modelKeys[r.Key] {
		return &cfgEditor{key: r.Key, kind: "model", text: val}
	}
	opts := r.Options
	if r.Key == "auto.agent" || r.Key == "session.agent" {
		opts = append([]string{""}, agents.CLIs...)
	}
	if len(opts) > 0 {
		return &cfgEditor{key: r.Key, kind: "pick", opts: opts, sel: max(slices.Index(opts, val), 0)}
	}
	if c := listChoices(r); c != nil {
		e := &cfgEditor{key: r.Key, kind: "multi", opts: slices.Clone(c), on: map[string]bool{}}
		for _, v := range strings.Split(val, ",") {
			if v = strings.TrimSpace(v); v != "" {
				e.on[v] = true
				if !slices.Contains(e.opts, v) {
					e.opts = append(e.opts, v)
				}
			}
		}
		return e
	}
	if r.Secret {
		val = ""
	}
	return &cfgEditor{key: r.Key, kind: "text", text: val}
}

// value is what the editor saves.
func (e *cfgEditor) value() string {
	switch e.kind {
	case "pick":
		return e.opts[e.sel]
	case "chain":
		return strings.Join(e.opts, ",")
	case "multi":
		var out []string
		for _, o := range e.opts {
			if e.on[o] {
				out = append(out, o)
			}
		}
		return strings.Join(out, ",")
	}
	return strings.TrimSpace(e.text)
}

// editKey handles a key while the inline editor is open.
func (m chatView) editKey(msg tea.KeyPressMsg, r api.SettingRow) (tea.Model, tea.Cmd) {
	e := *m.cfgEd
	k := msg.String()
	switch {
	case k == "esc":
		m.cfgEd = nil
		return m, nil
	case e.kind == "chain" && k == "enter" && strings.TrimSpace(e.text) != "":
		x, err := roles.Parse(e.text)
		if err != nil {
			m.status(err.Error())
			break
		}
		e.opts, e.text = append(slices.Clone(e.opts), x.String()), ""
		e.sel = len(e.opts) - 1
	case e.kind == "chain" && k == "enter" && e.sel >= len(e.opts):
		return m.openModelTarget(r.Key)
	case k == "enter":
		m.cfgEd = nil
		return m.applySetting(r, e.value())
	case e.kind == "chain" && (k == "shift+up" || k == "shift+down") && e.sel < len(e.opts):
		d := 1
		if k == "shift+up" {
			d = -1
		}
		if j := e.sel + d; len(e.opts) > 1 && j >= 0 && j < len(e.opts) {
			e.opts = slices.Clone(e.opts)
			e.opts[e.sel], e.opts[j] = e.opts[j], e.opts[e.sel]
			e.sel = j
		}
	case e.kind == "chain" && k == "ctrl+t" && e.sel < len(e.opts):
		x := e.opts[e.sel]
		e.opts = append([]string{x}, slices.Delete(slices.Clone(e.opts), e.sel, e.sel+1)...)
		e.sel = 0
	case e.kind == "chain" && k == "delete" && e.sel < len(e.opts):
		e.opts = slices.Delete(slices.Clone(e.opts), e.sel, e.sel+1)
		e.sel = min(e.sel, max(len(e.opts)-1, 0))
	case e.kind == "chain" && k == "backspace":
		if r := []rune(e.text); len(r) > 0 {
			e.text = string(r[:len(r)-1])
		}
	case e.kind == "chain" && (k == "up" || k == "down"):
		e.sel = wrapStep(e.sel, map[string]int{"up": -1, "down": 1}[k], len(e.opts)+1)
	case e.kind == "chain" && msg.Text != "" && k != "space":
		e.text += msg.Text
	case e.kind != "text" && k == "up":
		e.sel = wrapStep(e.sel, -1, len(e.opts))
	case e.kind != "text" && k == "down":
		e.sel = wrapStep(e.sel, 1, len(e.opts))
	case e.kind == "multi" && (k == "space" || k == "x"):
		on := map[string]bool{}
		for o, v := range e.on {
			on[o] = v
		}
		on[e.opts[e.sel]] = !on[e.opts[e.sel]]
		e.on = on
	case e.kind == "text" && k == "backspace":
		if r := []rune(e.text); len(r) > 0 {
			e.text = string(r[:len(r)-1])
		}
	case e.kind == "text" && k == "ctrl+u":
		e.text = ""
	case e.kind == "text" && k == "space":
		e.text += " "
	case e.kind == "text" && msg.Text != "":
		e.text += msg.Text
	}
	m.cfgEd = &e
	return m, nil
}

// modelKeys are the settings that name a model: enter opens the model picker on them.
var modelKeys = map[string]bool{"session.model": true, "btw.model": true, "warden.worker_model": true}

// modelTarget is the /config setting the model picker fills: a role's chain gets an entry added,
// any other key is saved. extras are values offered above the models (session, route); bare
// saves the model ID alone, without its agent.
type modelTarget struct {
	key    string
	chain  bool
	bare   bool
	extras []string
}

// extraHints say what an extra value of the model picker means.
var extraHints = map[string]string{"session": "the session's own agent and model", "route": "cheap, mid or strong per task"}

// entry is what picking r saves: an extra as is, the bare model ID, api:<provider>/<model>,
// <agent> for its default model, else <agent>:<model>.
func (t modelTarget) entry(r modelRow) string {
	switch {
	case r.extra, t.bare:
		return r.m.ID
	case strings.HasPrefix(r.agent, "api:") && r.m.ID != "":
		return r.agent + "/" + r.m.ID
	case r.m.ID == "":
		return r.agent
	}
	return r.agent + ":" + r.m.ID
}

// readyAgents are the agents the model picker lists: the ready ones setup found, else every CLI.
func (m chatView) readyAgents() []string {
	var out []string
	if m.setupSt != nil {
		for _, a := range m.setupSt.Agents {
			if a.Ready {
				out = append(out, a.Name)
			}
		}
	}
	if len(out) == 0 {
		out = slices.Clone(agents.CLIs)
	}
	return out
}

// openModelTarget opens the model picker for /config's key: every ready agent's models (for
// session.model only the new-session agent's), with session or route above them where key takes
// them, and typing names any other model.
func (m chatView) openModelTarget(key string) (tea.Model, tea.Cmd) {
	t := modelTarget{key: key, chain: strings.HasPrefix(key, "roles."), bare: key == "session.model" || key == "warden.worker_model"}
	switch {
	case t.chain, key == "btw.model":
		t.extras = []string{"session"}
	case key == "warden.worker_model":
		t.extras = []string{"route", "session"}
	}
	names := m.readyAgents()
	if key == "session.model" {
		a := ""
		for _, r := range m.palSet {
			if r.Key == "session.agent" {
				a = cmp.Or(r.Value, r.Default)
			}
		}
		if a == "" && m.setupSt != nil {
			a = m.setupSt.Default.Agent
		}
		names = []string{cmp.Or(a, names[0])}
	}
	cmd := m.openModels(names[0], names)
	m.modelTo = &t
	return m, cmd
}

// modelPicked takes the picker's row r back to /config: a chain gets the entry added, any other
// setting is saved.
func (m chatView) modelPicked(r modelRow) (tea.Model, tea.Cmd) {
	t := *m.modelTo
	m.modelTo, m.overlay = nil, overlayConfig
	v := t.entry(r)
	if t.chain {
		x, err := roles.Parse(v)
		if err != nil || m.cfgEd == nil || m.cfgEd.key != t.key {
			if err != nil {
				m.status(err.Error())
			}
			return m, nil
		}
		e := *m.cfgEd
		if !slices.Contains(e.opts, x.String()) {
			e.opts = append(slices.Clone(e.opts), x.String())
		}
		e.sel = slices.Index(e.opts, x.String())
		m.cfgEd = &e
		return m, nil
	}
	for _, row := range m.cfgAll() {
		if row.Key == t.key {
			return m.applySetting(row, v)
		}
	}
	return m, nil
}
