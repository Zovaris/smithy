package chat

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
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

// activeContext is the open session's context, the one source for the composer, the sidebar and
// /context. The daemon's estimate wins over the last measured turn only when it came later (after
// a compaction); an estimate fetched for a session that has a measured turn does not.
func (m chatView) activeContext() (model string, used, window int64, estimated bool) {
	model = m.curModel()
	agent := ""
	if s, ok := m.session(); ok {
		agent = s.agent
	} else if m.setupSt != nil {
		agent = m.setupSt.Default.Agent
	}
	agent, _, _ = strings.Cut(strings.TrimPrefix(agent, "acp:"), "/")
	if model == "" && m.context != nil {
		model = m.context.Model
	}
	window, _ = config.CapWindow(m.modelLists[agent].Window(model), agent, model)
	measured := m.ctx[m.current]
	if m.context != nil {
		if m.context.Model == model || m.context.Model == "" {
			if m.context.Window > 0 {
				window = m.context.Window
			}
			if m.context.Estimated && measured > 0 {
				return model, measured, window, false
			}
			return model, m.context.Used, window, m.context.Estimated
		}
		return model, 0, window, false
	}
	return model, measured, window, false
}

func pctOf(used, window int64) int64 { return (used*100 + window/2) / window }

// contextIndicator is the composer's short context figure, "28% ctx"; "" when nothing is known.
func (m chatView) contextIndicator() string {
	_, used, window, estimated := m.activeContext()
	mark := ""
	if estimated {
		mark = "~"
	}
	switch {
	case used > 0 && window > 0:
		return fmt.Sprintf("%s%d%% ctx", mark, pctOf(used, window))
	case used > 0:
		return mark + kTokUp(used) + " ctx"
	}
	return ""
}

// cacheIndicator is the last turn's cache hit rate and, when known, the time its cache has left;
// "" when the agent reports no cache figures.
func (m chatView) cacheIndicator() string {
	if m.current == "" {
		return ""
	}
	u := m.turnCache[m.current]
	hit, known := u.CacheHitRate()
	if !known {
		return ""
	}
	label := fmt.Sprintf("cache %.0f%%", hit)
	if u.CacheExpiresAt == nil {
		return label
	}
	left := u.CacheExpiresAt.Sub(m.clockNow())
	if left <= 0 {
		return label
	}
	minutes := int((left + time.Minute - 1) / time.Minute)
	mark := ""
	if u.CacheExpiryMinimum {
		mark = "≥ "
		minutes = int(left / time.Minute)
	}
	if minutes == 0 {
		return label + " · <1m left"
	}
	return fmt.Sprintf("%s · %s%dm left", label, mark, minutes)
}

// telemetry is the composer chip row's right side: context share and cache, dim labels.
func (m chatView) telemetry() string {
	if m.overlay == overlayPalette {
		return ""
	}
	t := m.th
	parts := nonEmpty(m.contextIndicator(), m.cacheIndicator())
	return t.Fg(t.Muted).Render(strings.Join(parts, " "+t.G.Dot+" "))
}

func (m chatView) contextBox(screen []string, w, h int) []string {
	t := m.th
	bw := max(min(72, w-8), min(w, 40))
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	kv := func(k, v string, kc, vc color.Color) string {
		return row(spread("  "+t.Fg(kc).Render(k), t.Fg(vc).Render(v)+"  ", bw))
	}
	out := []string{fill(on(t.Accent), bw, spread(t.Fg(t.Surface).Bold(true).Render(" Context"), t.Fg(t.Surface).Render("esc  "), bw)), row("")}
	r := m.context
	if r == nil {
		out = append(out, row("  "+t.Fg(t.Muted).Render("reading context…")), row(""))
		return m.overBox(screen, out, w)
	}
	model, used, window, estimated := m.activeContext()
	count := "—"
	if used > 0 {
		count = kTokUp(used)
		if estimated {
			count = "~" + count
		}
	}
	share := ""
	if used > 0 && window > 0 {
		share = fmt.Sprintf("%d%%", pctOf(used, window))
	}
	of := count
	if window > 0 {
		of += " of " + kTokUp(window)
		if m.context != nil && m.context.LimitFrom != "" && m.context.Window == window {
			of += " (" + m.context.LimitFrom + " limit)"
		}
	}
	out = append(out, row(spread("  "+t.Fg(t.Strong).Bold(true).Render(of)+t.Fg(t.Muted).Render(" tokens"), t.Fg(t.Strong).Bold(true).Render(share)+"  ", bw)))
	if window > 0 {
		frac := 0.0
		if used > 0 {
			frac = float64(used) / float64(window)
		}
		if parts, reserved := m.contextParts(used, estimated); len(parts) > 0 {
			out = append(out, row("  "+m.segBar(bw-4, parts, window, reserved)))
		} else {
			out = append(out, row("  "+m.meter(bw-4, frac)))
		}
	}
	out = append(out, row(""))
	if model != "" {
		out = append(out, kv("Model", model, t.Muted, t.Text))
	}
	if c := m.cacheIndicator(); c != "" {
		out = append(out, kv("Cache hit", strings.TrimPrefix(c, "cache "), t.Muted, t.Text))
	}
	if parts, reserved := m.contextParts(used, estimated); len(parts) > 0 && window > 0 {
		label := "Prompt contents"
		if r.Estimated || r.Used != used || estimated {
			label += " (estimated)"
		} else {
			label += " (categories estimated)"
		}
		out = append(out, row(""), row("  "+t.Fg(t.Strong).Bold(true).Render(label)))
		legend := func(swatch, name string, tokens int64, nc color.Color) string {
			pct := fmt.Sprintf("%.1f%%", float64(tokens)*100/float64(window))
			return row(spread("  "+swatch+" "+t.Fg(nc).Render(name), t.Fg(t.Text).Render(fmt.Sprintf("%8s", kTokUp(tokens)))+t.Fg(t.Muted).Render(fmt.Sprintf("%8s", pct))+"  ", bw))
		}
		looks := m.partLooks(parts)
		for _, p := range parts {
			nc := t.Muted
			if looks[p.Name].color == t.Accent {
				nc = t.Strong
			}
			out = append(out, legend(m.look(looks[p.Name], 2), p.Name, p.Tokens, nc))
		}
		if reserved > 0 {
			out = append(out, legend(m.look(looks[partReserved], 2), "Autocompact buffer", reserved, t.Dim))
		}
		if free := window - used - reserved; free > 0 {
			out = append(out, legend(m.look(looks[partFree], 2), "Free space", free, t.Dim))
		}
		visible := max(h-len(out)-10, 0)
		start := min(m.contextOffset, max(len(r.ToolDetails)-visible, 0))
		end := min(start+visible, len(r.ToolDetails))
		for _, item := range r.ToolDetails[start:end] {
			out = append(out, kv("     "+item.Name, kTokUp(item.Tokens), t.Dim, t.Dim))
		}
		if len(r.ToolDetails) > visible && visible > 0 {
			out = append(out, kv("", fmt.Sprintf("tools %d–%d of %d", start+1, end, len(r.ToolDetails)), t.Dim, t.Dim))
		}
	}
	foot := "r refresh · esc close"
	if len(r.ToolDetails) > 0 {
		foot = "↑↓ tools · r refresh · esc close"
	}
	out = append(out, row(""), row(spread("", t.Fg(t.Dim).Render(foot)+"  ", bw)))
	return m.overBox(screen, out, w)
}

const (
	partReserved = "reserved"
	partFree     = "free"
)

// contextParts is the open session's prompt split, balanced to used when used was measured, and
// the room its harness keeps free before compacting; nil when the daemon sent no split.
func (m chatView) contextParts(used int64, estimated bool) ([]usage.ContextItem, int64) {
	r := m.context
	if r == nil || !r.Breakdown {
		return nil, 0
	}
	total := used
	if estimated {
		total = 0
	}
	return usage.Balance(slices.Clone(r.Categories()), total), r.Reserved
}

// partLook is how one bar segment or legend key draws: a shade glyph in one colour.
type partLook struct {
	glyph string
	color color.Color
}

// partLooks gives every part one hue: the largest is solid accent and stands out alone; the rest
// alternate two muted shades so neighbours stay apart; free space is the lightest shade and the
// reserved room a hatch, both dim.
func (m chatView) partLooks(parts []usage.ContextItem) map[string]partLook {
	t := m.th
	solid, dense, light, faint, hatch := "█", "▓", "▒", "░", "╱"
	if !t.G.Unicode || t.Plain {
		solid, dense, light, faint, hatch = "#", "=", "-", ".", "/"
	}
	big := 0
	for i, p := range parts {
		if p.Tokens > parts[big].Tokens {
			big = i
		}
	}
	out := map[string]partLook{partFree: {faint, t.Border}, partReserved: {hatch, t.Dim}}
	alt := 0
	for i, p := range parts {
		if i == big {
			out[p.Name] = partLook{solid, t.Accent}
			continue
		}
		out[p.Name] = partLook{[]string{dense, light}[alt%2], t.Muted}
		alt++
	}
	return out
}

func (m chatView) look(l partLook, n int) string {
	if n <= 0 {
		return ""
	}
	return m.th.Fg(l.color).Render(strings.Repeat(l.glyph, n))
}

// segBar is a w-cell bar of the window: each part in its shade, free space, then the reserved
// room at the right end.
func (m chatView) segBar(w int, parts []usage.ContextItem, window, reserved int64) string {
	if window <= 0 || w <= 0 {
		return ""
	}
	looks := m.partLooks(parts)
	var b strings.Builder
	cum, at := int64(0), 0
	for _, p := range parts {
		cum += p.Tokens
		end := min(max(int((cum*int64(w)+window/2)/window), at), w)
		if end == at && p.Tokens > 0 && at < w {
			end = at + 1
		}
		b.WriteString(m.look(looks[p.Name], end-at))
		at = end
	}
	res := min(int((reserved*int64(w)+window/2)/window), w-at)
	b.WriteString(m.look(looks[partFree], w-at-res))
	b.WriteString(m.look(looks[partReserved], res))
	return b.String()
}
