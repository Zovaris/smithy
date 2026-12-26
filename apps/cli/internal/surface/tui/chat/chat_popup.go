package chat

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

// slashCommand is one / command: what the popup, the help and the palette show.
type slashCommand struct{ name, args, desc string }

var slashCommands = []slashCommand{
	{"new", "", "start a new session; your next message opens it"},
	{"sessions", "[id]", "agents and sessions: open one by ID, or browse what waits on you"},
	{"projects", "", "every project the daemon knows: switch to one, add a folder, remove one from the list"},
	{"agent", "[name]", "the agent new sessions start with"},
	{"model", "[name]", "the model the open session runs, else new sessions; tab lists other agents"},
	{"effort", "[off|low|medium]", "reasoning effort: the open session's, else the next session's (agent.effort)"},
	{"tools", "", "enable or disable individual Smithy MCP tools"},
	{"mcps", "[add|remove]", "manage external MCP servers"},
	{"skills", "", "skills and MCP injected into every session"},
	{"config", "[filter]", "every setting in one place: grouped, searchable, ←→ changes a value"},
	{"theme", "[steel|frost|plum|moss|dune|dusk|rose|flexoki|tinta]", "the color theme this TUI and the web share (ui.theme)"},
	{"connect", "", "which daemon this chat talks to, and how to reach another"},
	{"servers", "", "saved servers: add, rename, make default, remove; this machine's devices"},
	{"inbox", "", "what the daemon told you, newest first: decisions, finished or failed sessions, red CI"},
	{"storage", "", "what smithy keeps on disk: delete old archived sessions, vacuum, clear logs and caches, delete worktrees"},
	{"web", "", "open the web UI in your browser"},
	{"remote", "", "reach this daemon from your phone or another machine"},
	{"tasks", "", "background tasks (ctrl+t): output, stop; !&cmd starts one, a long !cmd moves there"},
	{"queue", "", "reorder, edit or remove this session’s queued messages"},
	{"compact", "", "compact the open session's context"},
	{"fork", "[pick]", "a new session with the open one's conversation up to its last message, or pick the message; the original stays as it was"},
	{"cut", "", "continue in a new session from the compact summary (made first if there is none); the old session keeps its history and links to the new one"},
	{"handoff", "[to <agent>] [path]", "a subagent writes the open session's handoff file (.smithy/handoffs/); to <agent> starts a session there from it"},
	{"import", "[agent]", "start a session from one Claude Code, Codex or OpenCode left on this machine: pick it, tab picks the agent"},
	{"context", "", "current prompt use, context window and token breakdown"},
	{"files", "[path:line]", "the open session's folder, read-only: tree, tabs, ctrl+p jump, ctrl+f search, marks and diffs"},
	{"pr", "[number]", "the branch and its PR, or any PR of the repo (p picks one), read-only: diffs, review threads, commits and checks"},
	{"commits", "", "the open session's git history, read-only: graph, refs, ref picker, path and text filters, each commit's diff"},
	{"stop", "", "stop the open session's turn"},
	{"btw", "<question>", "a side thread about the open session: follow up in its pane; the turn goes on, answers stay out of its context"},
	{"goal", "[text|clear]", "pin a goal on the open session: the daemon continues it until met (session.goal_max_*)"},
	{"mode", "[minimal|expandable|verbose]", "how much of each turn the transcript shows"},
	{"log", "", "daemon events kept out of the transcript"},
	{"setup", "", "first run: every agent ready or missing, with its fix"},
	{"help", "", "keys and commands"},
	{"serve", "[on|off]", "serve mode: off launches nothing new (auto.paused)"},
	{"set", "[<key> <value>]", "save a setting in your user file (smithy config set); bare, list them"},
	{"unset", "<key>", "put a setting back to its default"},
	{"keys", "", "stored API keys, masked, and how to add or remove one"},
	{"key", "rm <service>", "remove a stored API key"},
	{"doctor", "", "run smithy doctor on the daemon's machine"},
	{"memory", "", "what agents remember about this project and you: search, edit, forget, approve proposals"},
	{"plans", "", "plans: each one's spec and tasks, their status and PRs; open a task file (read-only)"},
	{"stats", "", "the forge: agents, incoming, decisions, done, activity, worktrees, plans, system, history"},
	{"usage", "", "tokens in, out and cached, and cost: this session, today, this week, all time, per agent and model"},
	{"channels", "[test [name]]", "chat channels and bots: add, edit, test, remove; test sends a test message to one or all"},
	{"board", "[task dir]", "the task files by status: move, filter by task dir, open a file or its PR"},
	{"chill", "", "while a turn runs, a calm full-screen forge; asks and finished sessions show on it, ↑ replies, esc returns"},
	{"sidebar", "", "show or hide the right sidebar: context, cost and linked PRs"},
	{"links", "[TK-123|#12|PR url]", "this session's PRs and issues, live; with a ref, link it"},
	{"decisions", "", "what waits on you: answer each question and approval in turn"},
	{"bench", "", "the agent bench, in the web UI"},
	{"bots", "", "your bots: who needs you, what is new and the last word; enter talks with one, → shows its routines (tab: the sessions)"},
	{"automations", "", "workflows and cron"},
	{"workflows", "", "workflows: run, watch a run live, steps, history, edit"},
	{"cron", "", "cron: a workflow or a prompt on time or on an event; templates, run now, pause, history"},
	{"run", "<workflow> [input=value]", "run a workflow now with these inputs"},
	{"auto", "", "auto mode: on builds issues labeled auto, off stops new work"},
	{"tend", "", "the batch PRs the daemon keeps green, and what it is doing on each"},
	{"detach", "", "quit and leave the daemon running"},
	{"quit", "", "leave; a background daemon keeps running"},
	{"exit", "", "alias of /quit"},
}

// argHints is the ghost text the composer shows after a command while its argument is empty;
// the web's lib/args.ts keeps the same words.
var argHints = map[string]string{
	"btw":      "ask a side question…",
	"handoff":  "to agent, or a path",
	"import":   "agent to start it on",
	"goal":     "what done looks like, or clear",
	"model":    "model name",
	"effort":   "level, or off",
	"theme":    "theme name, light or dark",
	"mode":     "minimal, expandable or verbose",
	"links":    "TK-123, #12 or a PR url",
	"run":      "workflow [input=value]",
	"set":      "key value",
	"unset":    "key",
	"key":      "rm service",
	"serve":    "on or off",
	"sessions": "session id",
	"agent":    "agent name",
	"config":   "filter",
	"board":    "task dir",
}

// argNeeded are the commands that do nothing without their argument: enter waits for it.
var argNeeded = []string{"btw"}

// commandArg splits a composer line that starts with a command into the command, the rest and
// the hint to show while the rest is empty; ok is false for anything else.
func commandArg(v string) (cmd, rest, hint string, ok bool) {
	if !strings.HasPrefix(v, "/") || strings.Contains(v, "\n") {
		return "", "", "", false
	}
	name, _, _ := strings.Cut(v[1:], " ")
	if !isCommand(name) {
		return "", "", "", false
	}
	cmd, rest = "/"+name, v[1+len(name):]
	if strings.TrimSpace(rest) == "" {
		hint = argHints[name]
		if hint != "" && rest == "" {
			hint = " " + hint
		}
	}
	return cmd, rest, hint, true
}

// skillHint is the ghost text after a skill name: a skill reads the rest of the message.
const skillHint = "add a message…"

// skillArg is commandArg for an installed skill: the skill, the rest and its hint.
func (m chatView) skillArg(v string) (cmd, rest, hint string, ok bool) {
	if m.setupSt == nil || !strings.HasPrefix(v, "/") || strings.Contains(v, "\n") {
		return "", "", "", false
	}
	name, _, _ := strings.Cut(v[1:], " ")
	if m.setupSt.Paths[name] == "" || isCommand(name) {
		return "", "", "", false
	}
	cmd, rest = "/"+name, v[1+len(name):]
	switch {
	case rest == "":
		hint = " " + skillHint
	case strings.TrimSpace(rest) == "":
		hint = skillHint
	}
	return cmd, rest, hint, true
}

func isCommand(name string) bool {
	for _, c := range slashCommands {
		if c.name == name {
			return true
		}
	}
	return false
}

// popupItem is one row of the / or @ popup: what tab puts in the input, and its description.
// skill marks a skill row, drawn apart from the commands.
type popupItem struct {
	fill, label, desc string
	skill             bool
}

// slashPopup is the / menu for q: commands, then skills, each whose name holds q (or, from three
// letters on, whose description does), name-prefix matches first.
func (m chatView) slashPopup(q string) []popupItem {
	var first, rest []popupItem
	add := func(it popupItem, name string) {
		switch {
		case strings.HasPrefix(name, q):
			first = append(first, it)
		case strings.Contains(name, q) || len(q) >= 3 && strings.Contains(strings.ToLower(it.desc), q):
			rest = append(rest, it)
		}
	}
	for _, c := range slashCommands {
		add(popupItem{fill: "/" + c.name + " ", label: "/" + c.name, desc: c.desc}, c.name)
	}
	cmds := slices.Concat(first, rest)
	first, rest = nil, nil
	if m.setupSt != nil {
		for _, s := range m.setupSt.Skills {
			if p := m.setupSt.Paths[s]; p != "" && !isCommand(s) {
				add(popupItem{fill: "/" + s + " ", label: "/" + s, desc: skillDir(p), skill: true}, s)
			}
		}
	}
	return append(cmds, append(first, rest...)...)
}

// effortPopup completes /effort with the levels the current agent takes, default first.
func (m chatView) effortPopup(q string) []popupItem {
	if strings.Contains(q, " ") {
		return nil
	}
	agent := ""
	if s := m.openSession(); s != nil {
		agent = s.agent
	} else if m.setupSt != nil {
		agent = m.setupSt.Default.Agent
	}
	if agent != "" && !agents.EffortFlags[agent] {
		return nil
	}
	var out []popupItem
	for _, e := range append([]string{"default"}, agents.Effort().Levels...) {
		if !strings.HasPrefix(e, strings.ToLower(q)) {
			continue
		}
		desc := ""
		switch e {
		case "default":
			desc = "off: back to the agent.effort setting"
		case agents.MaxEffort:
			desc = "the top level smithy allows"
		}
		out = append(out, popupItem{fill: "/effort " + e, label: "/effort " + e, desc: desc})
	}
	if len(out) == 1 && out[0].fill == "/effort "+q {
		return nil
	}
	return out
}

// popupAgent is the agent /model and /effort complete for: the open session's, else the default.
func (m chatView) popupAgent() string {
	if s := m.openSession(); s != nil {
		return s.agent
	}
	if m.setupSt != nil {
		return m.setupSt.Default.Agent
	}
	return ""
}

// popModelsMsg is the /model popup's list as the agent reported it.
type popModelsMsg struct{ l models.List }

// loadPopModels fetches the agent's models once /model is typed and they are not loaded.
func (m chatView) loadPopModels() tea.Cmd {
	agent := m.popupAgent()
	api, ok := m.setup.(modelsAPI)
	if !ok || agent == "" || !strings.HasPrefix(m.input.Value(), "/model ") || m.popModels != nil && m.popModels.Agent == agent {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, _ := api.Models(ctx, agent, false)
		l.Agent = agent
		return popModelsMsg{l}
	}
}

// modelPopup completes /model with the current agent's models whose id or name holds q.
func (m chatView) modelPopup(q string) []popupItem {
	if strings.Contains(q, " ") || m.popModels == nil || m.popModels.Agent != m.popupAgent() {
		return nil
	}
	q = strings.ToLower(q)
	var out []popupItem
	for _, x := range m.popModels.Models {
		if strings.Contains(strings.ToLower(x.ID), q) || strings.Contains(strings.ToLower(x.Name), q) {
			out = append(out, popupItem{fill: "/model " + x.ID, label: "/model " + x.ID, desc: x.Name})
		}
	}
	if len(out) == 1 && strings.EqualFold(out[0].fill, "/model "+q) {
		return nil
	}
	return out
}

const popupMax = 8

// popup is the open / or @ popup's rows for the input as typed; nil when none is open.
func (m chatView) popup() []popupItem {
	v := m.input.Value()
	if m.overlay != overlayNone || strings.Contains(v, "\n") {
		return nil
	}
	if strings.HasPrefix(v, "/effort ") {
		return m.effortPopup(strings.TrimPrefix(v, "/effort "))
	}
	if strings.HasPrefix(v, "/model ") {
		return m.modelPopup(strings.TrimPrefix(v, "/model "))
	}
	if strings.HasPrefix(v, "/") && !strings.Contains(v, " ") {
		out := m.slashPopup(strings.ToLower(v[1:]))
		if len(out) == 1 && out[0].label == v {
			return nil
		}
		for i, it := range out {
			if it.label == v {
				copy(out[1:i+1], out[:i])
				out[0] = it
			}
		}
		return out
	}
	at := strings.LastIndexByte(v, '@')
	if at < 0 || (at > 0 && v[at-1] != ' ') || strings.ContainsAny(v[at:], " \t") {
		return nil
	}
	q := strings.ToLower(v[at+1:])
	var hits []string
	for _, f := range m.fileList() {
		if strings.Contains(strings.ToLower(f), q) {
			hits = append(hits, f)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		bi, bj := strings.HasPrefix(strings.ToLower(filepath.Base(hits[i])), q), strings.HasPrefix(strings.ToLower(filepath.Base(hits[j])), q)
		if bi != bj {
			return bi
		}
		return len(hits[i]) < len(hits[j])
	})
	out := make([]popupItem, 0, popupMax)
	for _, f := range hits {
		if len(out) == popupMax {
			break
		}
		out = append(out, popupItem{fill: v[:at] + "@" + f + " ", label: f})
	}
	return out
}

// fileList is the folder's files for the @ popup, walked once: no dot folders, no
// node_modules or vendor, at most 5000.
func (m chatView) fileList() []string {
	if m.files != nil && m.files.dir == m.dir {
		return m.files.list
	}
	dir := m.dir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	var list []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if len(list) >= 5000 {
			return filepath.SkipAll
		}
		if rel, err := filepath.Rel(dir, p); err == nil {
			list = append(list, filepath.ToSlash(rel))
		}
		return nil
	})
	if m.files != nil {
		m.files.dir, m.files.list = m.dir, list
	}
	return list
}

type fileCache struct {
	dir  string
	list []string
}

// popupKey handles the keys an open popup takes: up/down move, tab completes, enter on a
// command completes and runs it.
func (m chatView) popupKey(msg tea.KeyPressMsg, items []popupItem) (chatView, tea.Cmd, bool) {
	switch msg.String() {
	case "up":
		m.popSel = wrapStep(m.popSel, -1, len(items))
	case "down":
		m.popSel = wrapStep(m.popSel, 1, len(items))
	case "tab":
		m.input.SetValue(items[min(m.popSel, len(items)-1)].fill)
		m.input.CursorEnd()
		m.popSel = 0
	case "enter":
		it := items[min(m.popSel, len(items)-1)]
		m.popSel = 0
		if !strings.HasPrefix(it.label, "/") || needsArgs(it.label[1:]) {
			m.input.SetValue(it.fill)
			m.input.CursorEnd()
			return m, nil, true
		}
		m.input.SetValue("")
		n, cmd := m.command(it.label)
		return n.(chatView), cmd, true
	case "esc":
		m.input.SetValue("")
		m.popSel = 0
	default:
		return m, nil, false
	}
	return m, nil, true
}

// skillGlyph marks a skill row in the / menu.
func skillGlyph(t kit.Theme) string {
	if t.Uni {
		return "◆"
	}
	return "*"
}

// popupRows draws the popup as a raised list w wide, the selected row marked by the accent bar
// floatBox uses.
func (m chatView) popupRows(items []popupItem, w int) []string {
	t := m.th
	bg, focus := on(t.Raised), on(t.Focus)
	bar := railGlyph(t.G.Unicode)
	room := max(min(len(items), popupMax, m.rows()), 1)
	start := max(0, min(m.popSel-room+1, len(items)-room))
	lw := 0
	for _, it := range items[start:min(start+room, len(items))] {
		lw = max(lw, ansi.StringWidth(it.label))
	}
	var out []string
	for i := start; i < len(items) && i < start+room; i++ {
		it := items[i]
		label, mark, st := t.Fg(t.Text), "  ", bg
		if i == m.popSel {
			label, mark, st = t.Fg(t.Strong).Bold(true), t.Fg(t.Accent).Render(bar)+" ", focus
		}
		glyph := "  "
		if it.skill {
			glyph = t.Fg(t.Info).Render(skillGlyph(t)) + " "
			if i != m.popSel {
				label = t.Fg(t.Info)
			}
		}
		r := mark + glyph + label.Render(it.label) + strings.Repeat(" ", lw-ansi.StringWidth(it.label))
		if it.desc != "" {
			desc := t.Fg(t.Dim)
			if it.skill {
				desc = t.Fg(t.Muted).Italic(true)
			}
			r += "   " + desc.Render(it.desc)
		}
		out = append(out, fill(st, w, ansi.Truncate(r, w-1, "…")))
	}
	return out
}

// popupWidth is the / and @ popup's width in a row of w: wide enough for whole descriptions.
func popupWidth(w int) int { return min(w, 100) }

// wrapStep moves i by d in a list of n, wrapping past either end.
func wrapStep(i, d, n int) int {
	if n <= 0 {
		return 0
	}
	return ((i+d)%n + n) % n
}

// needsArgs reports whether a command takes required arguments, so enter fills it in instead of running it bare.
func needsArgs(name string) bool {
	for _, c := range slashCommands {
		if c.name == name {
			return strings.HasPrefix(c.args, "<") || strings.HasPrefix(c.args, "rm ")
		}
	}
	return false
}
