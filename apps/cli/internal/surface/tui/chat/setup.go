package chat

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// setupAPI is the daemon's setup endpoints; *api.Client is one.
type setupAPI interface {
	Setup(ctx context.Context) (api.Setup, error)
	SetDefault(ctx context.Context, agent, model string) error
	SetKit(ctx context.Context, k api.KitChoice) error
	InstallSkills(ctx context.Context, harness string) (string, error)
	InstallAgent(ctx context.Context, agent string) (api.AgentInstall, error)
}

// agentInstallTimeout bounds one install from the TUI: a CLI install can take minutes.
const agentInstallTimeout = 11 * time.Minute

type agentInstalledMsg struct {
	name string
	res  api.AgentInstall
	err  error
}

// modelsAPI is the daemon's model list; *api.Client is one. A setupAPI without it gets
// the typed field only.
type modelsAPI interface {
	Models(ctx context.Context, agent string, refresh bool) (models.List, error)
}

type modelsLoadedMsg struct {
	request int
	agent   string
	l       models.List
	err     error
}

type setupStep int

const (
	stepAgent setupStep = iota
	stepModel
	stepEffort
	stepTheme
)

type setupLoadedMsg struct {
	s     api.Setup
	first bool
	err   error
}

type setupSavedMsg struct {
	note string
	err  error
}

type skillsInstalledMsg struct {
	out string
	err error
}

// loadSetup fetches GET /v1/setup; first opens the first-run overlay when no agent was ever chosen.
func (m chatView) loadSetup(first bool) tea.Cmd {
	api := m.setup
	if api == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		s, err := api.Setup(ctx)
		return setupLoadedMsg{s: s, first: first, err: err}
	}
}

func (m chatView) saveDefault(agent, model string) tea.Cmd {
	api := m.setup
	if api == nil {
		return nil
	}
	note := "new sessions start with " + agent
	if model != "" {
		note += " " + m.th.G.Dot + " model " + model
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		return setupSavedMsg{note: note, err: api.SetDefault(ctx, agent, model)}
	}
}

func (m chatView) saveKit(k api.KitChoice) tea.Cmd {
	api := m.setup
	if api == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		return setupSavedMsg{err: api.SetKit(ctx, k)}
	}
}

func (m chatView) installSkills() tea.Cmd {
	api := m.setup
	if api == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		out, err := api.InstallSkills(ctx, "")
		return skillsInstalledMsg{out: out, err: err}
	}
}

// installAgent runs agent's catalog install command on the daemon, with a longer wait than the
// other calls get.
func (m chatView) installAgent(name string) tea.Cmd {
	api := m.setup
	if api == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), agentInstallTimeout)
		defer cancel()
		res, err := api.InstallAgent(ctx, name)
		return agentInstalledMsg{name: name, res: res, err: err}
	}
}

// setupUpdate handles the setup messages; ok is false for any other message.
func (m chatView) setupUpdate(msg tea.Msg) (chatView, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case setupLoadedMsg:
		if msg.err != nil {
			m.setupNote = "could not read the agents: " + msg.err.Error()
			if m.overlay == overlayNone {
				m.system(m.setupNote)
			}
			return m, nil, true
		}
		m.setupSt = &msg.s
		if msg.first && (!m.onJoined && !msg.s.Chosen || m.welcome == welcomeSplash) && m.overlay == overlayNone {
			if m.input.Value() == "" {
				m.openWelcome()
				return m, m.loadWelcomeSettings(), true
			}
			m.welcome = welcomeOff
			m.system("/setup shows every agent ready or missing; /config changes any setting")
		}
		return m, nil, true
	case setupSavedMsg:
		if msg.err != nil {
			m.setupNote = msg.err.Error()
			if m.overlay == overlayNone {
				m.system("error: " + msg.err.Error())
			}
			return m, nil, true
		}
		if m.overlay == overlaySetup || m.overlay == overlayPicker {
			m.overlay = overlayNone
		}
		if msg.note != "" && m.welcome != welcomeOff {
			m.welcomeNote = msg.note
		} else if msg.note != "" {
			m.system(msg.note)
		}
		if m.welcome != welcomeOff {
			n, cmd := m.welcomeSaved()
			return n, tea.Batch(cmd, n.loadSetup(false)), true
		}
		return m, m.loadSetup(false), true
	case btwMsg:
		m.btwDone(msg)
		return m, nil, true
	case handoffMsg:
		m.handoffDone(msg)
		return m, nil, true
	case sessionGoalSetMsg:
		m.sessionGoalSet(msg)
		return m, nil, true
	case sessionArchivedMsg:
		m.sessionArchived(msg)
		return m, nil, true
	case sessionCutMsg:
		m.cut(msg)
		return m, nil, true
	case sessionForkedMsg:
		m.forked(msg)
		return m, nil, true
	case sessionCompactMsg:
		if msg.err != nil {
			m.into(msg.id, chatMsg{who: "daemon", kind: "system", text: "could not compact: " + msg.err.Error()})
		}
		return m, nil, true
	case sessionModelSetMsg:
		m.sessionModelSet(msg)
		return m, nil, true
	case welcomeSettingsMsg:
		if msg.err != nil {
			m.setupNote = "could not read the settings: " + msg.err.Error()
		} else {
			m.welcomeSet = &msg.s
		}
		return m, nil, true
	case themeMsg:
		return m.themeLoaded(msg), nil, true
	case popModelsMsg:
		m.popModels = &msg.l
		return m, nil, true
	case modelsLoadedMsg:
		if msg.request != m.modelRequest || !slices.Contains(m.modelAgents, msg.agent) {
			return m, nil, true
		}
		rows := m.modelRows()
		l := msg.l
		if msg.err != nil {
			l.Error = msg.err.Error()
		}
		m.modelLists[msg.agent] = l
		next := m.modelRows()
		if m.modelIn == "" && m.modelSel == 0 && msg.agent == m.modelFor {
			m.modelSel = m.currentModelRow()
		} else if m.modelSel < len(rows) {
			selected := rows[m.modelSel]
			if i := slices.IndexFunc(next, func(row modelRow) bool {
				return row.agent == selected.agent && row.m.ID == selected.m.ID && row.other == selected.other
			}); i >= 0 {
				m.modelSel = i
			}
		}
		m.modelSel = min(m.modelSel, max(len(next)-1, 0))
		return m, nil, true
	case agentInstalledMsg:
		switch {
		case msg.err != nil:
			m.setupNote = msg.name + " not installed: " + msg.err.Error()
		case !msg.res.Found:
			m.setupNote = msg.name + " installed, but this smithy can't find it on its PATH yet. Add its folder and restart smithy."
		default:
			m.setupNote = msg.name + " installed."
		}
		return m, m.loadSetup(false), true
	case skillsInstalledMsg:
		out := strings.TrimSpace(msg.out)
		if msg.err != nil {
			out = strings.TrimSpace("install failed: " + msg.err.Error() + "\n" + out)
		}
		m.setupNote = lastLines(out, 3)
		return m, m.loadSetup(false), true
	}
	return m, nil, false
}

func lastLines(s string, n int) string {
	l := strings.Split(s, "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// openPicker opens the agent list (first run or ctrl+l) with the current default selected.
func (m *chatView) openPicker(o chatOverlay) {
	m.overlay, m.setupStep, m.setupNote, m.modelIn, m.setupSel = o, stepAgent, "", "", 0
	if m.setupSt == nil {
		return
	}
	cur := m.setupSt.Default.Agent
	for i, a := range m.setupSt.Agents {
		if a.Name == cur || strings.HasPrefix(cur, a.Name+"/") {
			m.setupSel = i
		}
	}
}

// askModel opens the model list for agent (a CLI, or api:<provider> whose model is required)
// and fetches what the agent reports.
func (m *chatView) askModel(agent string) tea.Cmd {
	return m.openModels(agent, []string{agent})
}

func (m *chatView) openModels(agent string, names []string) tea.Cmd {
	m.overlay, m.setupStep, m.modelFor, m.modelIn, m.setupNote, m.modelSel = overlayPicker, stepModel, agent, "", "", 0
	m.modelSess, m.modelTo = "", nil
	m.modelAgents = names
	m.modelLists = make(map[string]models.List)
	return m.loadModels(false)
}

func (m *chatView) loadModels(refresh bool) tea.Cmd {
	m.modelRequest++
	api, ok := m.setup.(modelsAPI)
	if !ok {
		return nil
	}
	request := m.modelRequest
	cmds := make([]tea.Cmd, 0, len(m.modelAgents))
	for _, agent := range m.modelAgents {
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			l, err := api.Models(ctx, agent, refresh)
			return modelsLoadedMsg{request: request, agent: agent, l: l, err: err}
		})
	}
	return tea.Batch(cmds...)
}

type modelRow struct {
	agent string
	m     models.Model
	other bool
	extra bool // a value the /config setting takes besides a model: session, route
}

func (m chatView) modelRows() []modelRow {
	query := strings.ToLower(strings.TrimSpace(m.modelIn))
	terms := strings.Fields(query)
	var rows []modelRow
	exact := false
	if m.modelTo != nil {
		for _, x := range m.modelTo.extras {
			if modelMatches(x+" "+extraHints[x], terms) {
				rows = append(rows, modelRow{m: models.Model{ID: x}, extra: true})
				exact = exact || x == query
			}
		}
	}
	for _, agent := range m.modelAgents {
		if !strings.HasPrefix(agent, "api:") && modelMatches(agent+" agent default", terms) {
			rows = append(rows, modelRow{agent: agent})
		}
		for _, x := range m.modelLists[agent].Models {
			if modelMatches(agent+" "+x.ID+" "+x.Name, terms) {
				rows = append(rows, modelRow{agent: agent, m: x})
				exact = exact || strings.EqualFold(x.ID, query)
			}
		}
	}
	if len(terms) == 1 && !exact && (len(m.modelAgents) == 1 || len(rows) == 0) {
		rows = append(rows, modelRow{agent: m.modelFor, m: models.Model{ID: strings.TrimSpace(m.modelIn)}, other: true})
	}
	return rows
}

func modelMatches(candidate string, terms []string) bool {
	candidate = strings.ToLower(candidate)
	for _, term := range terms {
		if !strings.Contains(candidate, term) {
			return false
		}
	}
	return true
}

func (m chatView) currentModelRow() int {
	var agent, model string
	if m.setupSt != nil {
		agent, model = m.setupSt.Default.Agent, m.setupSt.Default.Model
	}
	if strings.HasPrefix(agent, "api:") {
		agent, model, _ = strings.Cut(agent, "/")
	}
	if s := m.sessionByID(m.modelSess); s != nil {
		agent, model = s.agent, s.model
	}
	for i, r := range m.modelRows() {
		if r.agent == agent && r.m.ID == model {
			return i
		}
	}
	return 0
}

func (m chatView) agentLabel() string {
	if m.setupSt == nil {
		return ""
	}
	d := m.setupSt.Default
	if d.Model != "" {
		return d.Agent + " " + m.th.G.Dot + " " + d.Model
	}
	return d.Agent
}

func (m chatView) readyRow(name string) (agents.Ready, bool) {
	if m.setupSt == nil {
		return agents.Ready{}, false
	}
	for _, a := range m.setupSt.Agents {
		if a.Name == name {
			return a, true
		}
	}
	return agents.Ready{}, false
}

// pick acts on agent row a: an API provider, or any agent from the ctrl+l picker, shows its
// models; a ready CLI on first run becomes the default; a missing one shows its fix.
func (m *chatView) pick(a agents.Ready) tea.Cmd {
	switch {
	case !a.Ready && a.Installable && m.setup != nil:
		// The first pick shows the command; the second, on the same agent, runs it.
		if m.installAsk == a.Name {
			m.installAsk = ""
			m.setupNote = "installing " + a.Name + "…"
			return m.installAgent(a.Name)
		}
		m.installAsk = a.Name
		m.setupNote = a.Name + " is missing. Pick it again to install it by running: " + a.Fix
		return nil
	case !a.Ready:
		m.setupNote = a.Name + " is missing: " + a.Fix
		return nil
	case a.Kind == "api" || m.overlay == overlayPicker:
		return m.askModel(a.Name)
	}
	return m.saveDefault(a.Name, "")
}

// agentCommand is /agent [name]: no name opens the picker.
func (m chatView) agentCommand(arg string) (tea.Model, tea.Cmd) {
	if arg == "" {
		m.openPicker(overlayPicker)
		return m, m.loadSetup(false)
	}
	if a, ok := m.readyRow(arg); ok {
		cmd := m.pick(a)
		if m.setupNote != "" {
			m.system(m.setupNote)
			m.setupNote = ""
		}
		return m, cmd
	}
	if p, ok := strings.CutPrefix(arg, "api:"); ok && strings.Contains(p, "/") {
		return m, m.saveDefault(arg, "")
	}
	m.system("unknown agent " + arg + "; /agent lists the ones on this machine")
	return m, nil
}

func (m chatView) modelCommand(arg string) (tea.Model, tea.Cmd) {
	if _, ok := m.sess.(sessionModelAPI); ok {
		if s := m.openSession(); s != nil && !strings.HasPrefix(s.agent, "api:") {
			if arg != "" {
				return m, m.setSessionModel(s.id, arg, s.effort)
			}
			cmd := m.askModel(s.agent)
			m.modelSess = s.id
			return m, cmd
		}
	}
	if m.setupSt == nil || m.setupSt.Default.Agent == "" {
		m.system("pick an agent first: /agent")
		return m, nil
	}
	cur := m.setupSt.Default.Agent
	if strings.HasPrefix(cur, "api:") {
		cur, _, _ = strings.Cut(cur, "/")
	}
	if arg == "" {
		names := []string{cur}
		for _, a := range m.setupSt.Agents {
			if a.Ready && a.Name != cur {
				names = append(names, a.Name)
			}
		}
		cmd := m.openModels(cur, names)
		return m, cmd
	}
	if strings.HasPrefix(cur, "api:") {
		return m, m.saveDefault(cur+"/"+arg, "")
	}
	return m, m.saveDefault(cur, arg)
}

// setupKey handles keys while the first-run, picker or skills overlay is open.
func (m chatView) setupKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	if m.welcome != welcomeOff {
		if n, cmd, ok := m.welcomeKey(msg); ok {
			return n, cmd
		}
	}
	if m.overlay == overlaySkills {
		return m.skillsKey(msg)
	}
	if m.setupStep == stepModel {
		return m.modelKey(msg)
	}
	if m.setupStep == stepEffort {
		return m.effortKey(msg)
	}
	if m.setupStep == stepTheme {
		return m.themeKey(msg)
	}
	var rows []agents.Ready
	if m.setupSt != nil {
		rows = m.setupSt.Agents
	}
	switch k {
	case "esc", "ctrl+l":
		m.overlay = overlayNone
	case "up", "k":
		m.setupSel = wrapStep(m.setupSel, -1, len(rows))
		m.setupNote = ""
	case "down", "j":
		m.setupSel = wrapStep(m.setupSel, 1, len(rows))
		m.setupNote = ""
	case "m":
		if m.setupSel < len(rows) && rows[m.setupSel].Ready {
			return m, m.askModel(rows[m.setupSel].Name)
		}
	case "enter":
		if m.setupSel < len(rows) {
			m.welcomeAgent = rows[m.setupSel].Name
			return m, m.pick(rows[m.setupSel])
		}
	}
	return m, nil
}

// modelKey handles the model list: type to filter, ↑↓ to move, enter to save, ctrl+r to ask
// the agent again.
func (m chatView) modelKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := m.modelRows()
	switch msg.String() {
	case "esc":
		m.overlay = overlayNone
		if m.modelTo != nil {
			m.modelTo, m.overlay = nil, overlayConfig
		}
	case "up":
		m.modelSel = wrapStep(m.modelSel, -1, len(rows))
	case "down":
		m.modelSel = wrapStep(m.modelSel, 1, len(rows))
	case "ctrl+r":
		cmd := m.loadModels(true)
		return m, cmd
	case "backspace":
		if r := []rune(m.modelIn); len(r) > 0 {
			m.modelIn, m.modelSel = string(r[:len(r)-1]), 0
		}
	case "enter":
		if m.modelSel >= len(rows) {
			if strings.HasPrefix(m.modelFor, "api:") {
				m.setupNote = "an API agent needs a model: type its name"
			}
			return m, nil
		}
		row := rows[m.modelSel]
		if m.modelTo != nil {
			return m.modelPicked(row)
		}
		mod := row.m.ID
		if m.modelSess != "" {
			eff := ""
			if s := m.sessionByID(m.modelSess); s != nil {
				eff = s.effort
			}
			m.overlay = overlayNone
			return m, m.setSessionModel(m.modelSess, mod, eff)
		}
		if strings.HasPrefix(row.agent, "api:") {
			return m, m.saveDefault(row.agent+"/"+mod, "")
		}
		return m, m.saveDefault(row.agent, mod)
	default:
		if msg.Text != "" {
			m.modelIn, m.modelSel = m.modelIn+msg.Text, 0
		}
	}
	return m, nil
}

func (m chatView) skillsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.setupSt == nil {
		if msg.String() == "esc" {
			m.overlay = overlayNone
		}
		return m, nil
	}
	n := 1 + len(m.setupSt.Skills)
	switch msg.String() {
	case "esc":
		m.overlay = overlayNone
	case "up", "k":
		m.setupSel = wrapStep(m.setupSel, -1, n)
	case "down", "j":
		m.setupSel = wrapStep(m.setupSel, 1, n)
	case "space", " ", "enter":
		k := m.setupSt.Kit
		k.Skills = slices.Clone(k.Skills)
		if m.setupSel == 0 {
			k.MCP = !k.MCP
		} else {
			s := m.setupSt.Skills[m.setupSel-1]
			if i := slices.Index(k.Skills, s); i >= 0 {
				k.Skills = slices.Delete(k.Skills, i, i+1)
			} else {
				k.Skills = append(k.Skills, s)
			}
		}
		m.setupSt.Kit = k
		return m, m.saveKit(k)
	case "i":
		m.setupNote = "installing smithy skills into every detected harness…"
		return m, m.installSkills()
	}
	return m, nil
}
