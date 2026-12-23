// Package serveview is the compact live view smithy auto serve and the daemon draw in a terminal.
package serveview

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
	"github.com/charmbracelet/colorprofile"
)

// serveLines is how many recent events the serve view keeps.
const serveLines = 8

// serveView is the compact live view of smithy auto serve.
type serveView struct {
	th      kit.Theme
	sv      *auto.Server
	done    <-chan struct{}
	logs    <-chan string
	now     func() time.Time
	hb      *auto.Heartbeat
	st      auto.Status
	snap    stats.Snapshot
	load    func(time.Time) stats.Snapshot
	loaded  time.Time
	recent  []string
	confirm bool
	ended   bool // --once finished: the view stays until a key or holdOnce
	width   int
}

// holdOnce is how long the view stays after a --once cycle ends.
var holdOnce = 3 * time.Second

type serveQuit struct{}

type serveTick struct{}
type serveLog string
type serveDone struct{}

// RunServeView draws the serve view until done closes or the user confirms a stop (Esc, q or
// Ctrl+C, then y). It only reads files; the loop runs in smithy auto serve.
func RunServeView(done <-chan struct{}, sv *auto.Server, logs <-chan string) error {
	p := colorprofile.TrueColor
	if os.Getenv("NO_COLOR") != "" {
		p = colorprofile.Ascii
	}
	m := newServeView(done, sv, logs, kit.NewTheme(true, p, kit.Utf8Locale()), time.Now, stats.Load)
	_, err := tea.NewProgram(m).Run()
	return err
}

func newServeView(done <-chan struct{}, sv *auto.Server, logs <-chan string, th kit.Theme, now func() time.Time, load func(time.Time) stats.Snapshot) serveView {
	m := serveView{th: th, sv: sv, done: done, logs: logs, now: now, load: load, width: 80}
	m.refresh()
	return m
}

func (m *serveView) refresh() {
	t := m.now()
	m.hb, _ = auto.ReadServe()
	if s, err := auto.LoadSettings(); err == nil {
		m.st, _ = auto.StatusOf(s)
	}
	if t.Sub(m.loaded) >= 5*time.Second {
		m.snap, m.loaded = m.load(t), t
	}
}

func (m serveView) Init() tea.Cmd {
	return tea.Batch(m.tick(), m.waitLog(), m.waitDone())
}

func (m serveView) tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return serveTick{} })
}

func (m serveView) waitLog() tea.Cmd {
	return func() tea.Msg {
		select {
		case l := <-m.logs:
			return serveLog(l)
		case <-m.done:
			return serveDone{}
		}
	}
}

func (m serveView) waitDone() tea.Cmd {
	return func() tea.Msg { <-m.done; return serveDone{} }
}

func (m serveView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case serveDone:
		if m.sv == nil || !m.sv.Opt.Once || m.ended {
			return m, tea.Quit
		}
		m.ended = true
		m.refresh()
		return m, tea.Tick(holdOnce, func(time.Time) tea.Msg { return serveQuit{} })
	case serveQuit:
		return m, tea.Quit
	case serveTick:
		m.refresh()
		return m, m.tick()
	case serveLog:
		m.recent = append(m.recent, m.now().Format("15:04:05")+" "+kit.Clean(string(msg)))
		if len(m.recent) > serveLines {
			m.recent = m.recent[len(m.recent)-serveLines:]
		}
		return m, m.waitLog()
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		k := msg.String()
		if m.ended {
			return m, tea.Quit
		}
		if m.confirm {
			switch k {
			case "y", "Y", "enter", "ctrl+c":
				return m, tea.Quit
			default:
				m.confirm = false
			}
			return m, nil
		}
		switch k {
		case "esc", "q", "ctrl+c":
			m.confirm = true
		}
	}
	return m, nil
}

func (m serveView) View() tea.View {
	return tea.NewView(strings.Join(m.lines(), "\n"))
}

// lines renders the view: a status block, the recent events and the key hint.
func (m serveView) lines() []string {
	t := m.th
	mut, val := t.Fg(t.Muted), t.Fg(t.Text)
	now := m.now()
	w := max(m.width, 40)
	label := func(s string) string { return mut.Render(fmt.Sprintf(" %-9s", s)) }
	dot := mut.Render(" " + t.G.Dot + " ")
	hb := m.hb
	health := hb.Health(now)
	state := t.Fg(t.Err).Render(t.G.Off + " " + health)
	switch health {
	case "running":
		state = t.Fg(t.Ok).Render(t.G.On+" running") + dot + val.Render(fmt.Sprintf("pid %d", hb.PID)) + dot +
			val.Render("agent "+hb.Agent) + dot + mut.Render("up "+stats.Dur(now.Sub(hb.Started)))
	case "stale":
		state = t.Fg(t.Warn).Render(t.G.Half+" stale") + dot + mut.Render(fmt.Sprintf("pid %d", hb.PID))
	}
	out := []string{" " + t.Fg(t.Accent).Bold(!t.Plain).Render("smithy serve") + "  " + state}

	src := strings.Join(m.st.Sources, ", ")
	if src == "" {
		src = "-"
	}
	next := "-"
	loop := "-"
	if hb != nil {
		loop = hb.State
		if !hb.LastCycle.IsZero() {
			next = fmt.Sprintf("%ds", max(int(hb.LastCycle.Add(time.Duration(m.st.Every)*time.Second).Sub(now).Seconds()), 0))
		}
	}
	paused := ""
	if s, err := auto.LoadSettings(); err == nil && s.Paused {
		paused = dot + t.Fg(t.Warn).Render("paused")
	}
	out = append(out, label("sources")+val.Render(src)+dot+mut.Render("next poll ")+val.Render(next)+dot+mut.Render(loop)+paused)
	hours := "any time"
	if m.st.Hours != "" {
		hours = m.st.Hours
	}
	started, specs := " launched", ""
	if m.st.SpecsToday > 0 {
		started = fmt.Sprintf(" (%d launched, %s)", m.st.Today-m.st.SpecsToday, text.Plural(m.st.SpecsToday, "spec run", "spec runs"))
	}
	if n := len(m.st.Specs); n > 0 {
		specs = dot + mut.Render("specs ") + val.Render(fmt.Sprint(n))
	}
	out = append(out, label("today")+val.Render(fmt.Sprintf("%d / %d", m.st.Today, m.st.Cap))+mut.Render(started)+dot+
		mut.Render("queue ")+val.Render(fmt.Sprint(m.st.Queued))+specs+dot+mut.Render("hours ")+val.Render(hours))
	sess := mut.Render("none")
	if hb.SessionRunning() {
		sess = val.Render(fmt.Sprintf("pid %d", hb.SessionPID)) + dot + val.Render(hb.Agent) + dot +
			mut.Render(stats.Dur(now.Sub(hb.SessionAt))) + dot + mut.Render(kit.Short(layout.Tilde(hb.SessionLog), max(w-40, 20)))
	}
	out = append(out, label("session")+sess)
	working, waiting, stuck, ready, ci := stats.Counts(m.snap)
	out = append(out, label("workers")+val.Render(fmt.Sprintf("%d working", working))+dot+val.Render(fmt.Sprintf("%d waiting", waiting))+dot+
		val.Render(fmt.Sprintf("%d stuck", stuck))+dot+val.Render(fmt.Sprintf("%d ready", ready))+dot+val.Render(fmt.Sprintf("%d CI running", ci)))
	out = append(out, "", label("recent"))
	if len(m.recent) == 0 {
		out = append(out, mut.Italic(true).Render("  nothing yet"))
	}
	for _, l := range m.recent {
		out = append(out, "  "+val.Render(kit.Short(l, w-3)))
	}
	out = append(out, "")
	if m.ended {
		out = append(out, mut.Render(" --once done "+t.G.Dot+" any key closes"))
	} else if m.confirm {
		out = append(out, " "+t.Fg(t.Warn).Bold(!t.Plain).Render("stop serve? running agents keep going (y/n)"))
	} else {
		out = append(out, mut.Render(" esc/q stop "+t.G.Dot+" /stats in smithy for the full dashboard"))
	}
	return out
}
