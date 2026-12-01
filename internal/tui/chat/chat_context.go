//go:build harness

package chat

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/usage"
)

type contextAPI interface {
	Context(context.Context, string) (usage.ContextReport, error)
}

type contextMsg struct {
	id     string
	report usage.ContextReport
}

func (m chatView) openContext() (tea.Model, tea.Cmd) {
	if m.current == "" {
		m.system("open a session first to inspect its context")
		return m, nil
	}
	a, ok := m.cfg.(contextAPI)
	if !ok {
		m.system("/context needs a daemon this chat can reach")
		return m, nil
	}
	m.context, m.overlay, m.contextOffset = nil, overlayContext, 0
	id := m.current
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := a.Context(ctx, id)
		if err != nil {
			return sessionErrMsg{what: "/context", err: err}
		}
		return contextMsg{id: id, report: r}
	}
}

func (m chatView) contextKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "enter":
		m.overlay = overlayNone
	case "up", "k":
		m.contextOffset = max(m.contextOffset-1, 0)
	case "down", "j":
		if m.context != nil {
			m.contextOffset = min(m.contextOffset+1, max(len(m.context.ToolDetails)-1, 0))
		}
	case "pgup":
		m.contextOffset = max(m.contextOffset-8, 0)
	case "pgdown":
		if m.context != nil {
			m.contextOffset = min(m.contextOffset+8, max(len(m.context.ToolDetails)-1, 0))
		}
	case "r":
		return m.openContext()
	}
	return m, nil
}

func (m chatView) contextBox(screen []string, w, h int) []string {
	t := m.th
	bw := max(min(80, w-8), min(w, 40))
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	title := t.Fg(t.Surface).Bold(true).Render(" Context") + t.Fg(t.Surface).Render("   current prompt and model window")
	out := []string{fill(on(t.Accent), bw, spread(title, t.Fg(t.Surface).Render("esc  "), bw)), row("")}
	r := m.context
	if r == nil {
		out = append(out, row("  "+t.Fg(t.Muted).Render("reading context…")), row(""))
		return m.overBox(screen, out, w)
	}
	model := r.Model
	if model == "" {
		model = m.curModel()
	}
	window := r.Window
	if window <= 0 {
		window = usage.ContextWindow(model)
	}
	used := r.Used
	if used > 0 && window > 0 {
		pct := int((used*100 + window/2) / window)
		out = append(out, row(fmt.Sprintf("  %s of %s tokens   %d%%", kTokUp(used), kTokUp(window), pct)))
		out = append(out, row(m.meter(bw-4, float64(used)/float64(window))))
	} else if used > 0 {
		out = append(out, row("  "+kTokUp(used)+" tokens used · window unknown"))
	} else if window > 0 {
		out = append(out, row("  "+kTokUp(window)+" token window · use unavailable"))
	} else {
		out = append(out, row("  "+t.Fg(t.Muted).Render("context use and window unavailable")))
	}
	if model != "" {
		out = append(out, row("  Model  "+model))
	}
	if r.Estimated {
		out = append(out, row("  "+t.Fg(t.Dim).Render("total is estimated")))
	}
	if r.Breakdown {
		out = append(out, row(""), row("  "+t.Fg(t.Strong).Bold(true).Render("Prompt contents")))
		items := []struct {
			name   string
			tokens int64
			known  bool
		}{
			{"System", r.System, true}, {"Tools", r.Tools, r.ToolsKnown}, {"Skills", r.Skills, r.SkillsKnown}, {"History", r.History, true},
		}
		for _, item := range items {
			value := t.Fg(t.Text).Render(kTokUp(item.tokens) + " tokens")
			if !item.known {
				value = t.Fg(t.Dim).Render("unavailable")
			}
			out = append(out, row(spread(t.Fg(t.Muted).Render("  "+item.name), value, bw)))
		}
		out = append(out, row("  "+t.Fg(t.Dim).Render("category counts are estimates")))
		visible := max(h-len(out)-8, 0)
		start := min(m.contextOffset, max(len(r.ToolDetails)-visible, 0))
		end := min(start+visible, len(r.ToolDetails))
		for _, item := range r.ToolDetails[start:end] {
			out = append(out, row(spread(t.Fg(t.Dim).Render("    "+item.Name), t.Fg(t.Dim).Render(kTokUp(item.Tokens)), bw)))
		}
		if len(r.ToolDetails) > visible && visible > 0 {
			out = append(out, row(spread("", t.Fg(t.Dim).Render(fmt.Sprintf("tools %d–%d of %d", start+1, end, len(r.ToolDetails))), bw)))
		}
		if !r.Estimated && r.Used > 0 {
			known := r.System + r.History
			if r.ToolsKnown {
				known += r.Tools
			}
			if r.SkillsKnown {
				known += r.Skills
			}
			if extra := r.Used - known; extra > 0 {
				out = append(out, row(""), row(spread(t.Fg(t.Muted).Render("  Unattributed"), t.Fg(t.Text).Render(kTokUp(extra)+" tokens"), bw)))
				out = append(out, row("  "+t.Fg(t.Dim).Render("provider context outside available categories")))
			}
		}
	} else {
		out = append(out, row(""), row("  "+t.Fg(t.Muted).Render("category breakdown unavailable")))
	}
	foot := "esc close · r refresh"
	if r != nil && len(r.ToolDetails) > 0 {
		foot = "↑↓ scroll tools · pgup/pgdn · r refresh · esc close"
	}
	out = append(out, row(""), row(spread("", t.Fg(t.Dim).Render(foot), bw)))
	return m.overBox(screen, out, w)
}
