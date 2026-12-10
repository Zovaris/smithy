package chat

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// previewMark follows an option's label when the option carries a preview.
const previewMark = "◇ preview"

// askPreviews reports whether the open question has an option with a preview.
func (m chatView) askPreviews() bool {
	if len(m.pending) == 0 {
		return false
	}
	for _, p := range m.askCur().Previews {
		if strings.TrimSpace(p) != "" {
			return true
		}
	}
	return false
}

// askPreviewAt is the option whose preview shows: the one under the mouse, else the one the
// keyboard cursor rests on; -1 when that option has none.
func (m chatView) askPreviewAt() int {
	if len(m.pending) == 0 {
		return -1
	}
	d := m.askCur()
	i := m.card.sel
	if m.askHover > 0 {
		i = m.askHover - 1
	}
	if i < 0 || i >= len(d.Previews) || strings.TrimSpace(d.Previews[i]) == "" {
		return -1
	}
	return i
}

// askMotion tracks the option under the mouse; moving off it closes its preview.
func (m chatView) askMotion(msg tea.MouseMotionMsg) chatView {
	m.askHover = 0
	if !m.askPreviews() {
		return m
	}
	rows, at := m.askRows()
	top, shown := m.askPlace(make([]string, m.height), rows)
	at = at[len(at)-len(shown):]
	if j := msg.Y - top; j >= 0 && j < len(at) && at[j] >= 0 {
		m.askHover = at[j] + 1
	}
	return m
}

// askPopover hangs the open preview above the Questions panel, on its right, the way an image
// chip's preview hangs above its row.
func (m chatView) askPopover(out []string, top, cut int) []string {
	i := m.askPreviewAt()
	if i < 0 {
		return out
	}
	t, d := m.th, m.askCur()
	pw := min(72, cut-4)
	label, _, _ := strings.Cut(d.Options[i], " — ")
	body := append([]string{t.Fg(t.Dim).Render("preview " + t.G.Dot + " " + label), ""}, m.previewLines(d.Previews[i], pw-4)...)
	if room := top - headRows - 2; len(body) > room {
		body = body[:max(room, 1)]
	}
	box := strings.Split(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Border).Background(t.Overlay).Padding(0, 1).Width(pw).Render(strings.Join(body, "\n")), "\n")
	y := max(top-len(box), headRows)
	x := max(cut-pw-2, 0)
	for k, r := range box {
		if y+k < top && y+k < len(out) {
			out[y+k] = splice(out[y+k], r, x, cut)
		}
	}
	return out
}

// previewLines shows a preview's markdown as styled text: headings bold, fenced code and diffs
// tinted, image links named, everything at most w wide.
func (m chatView) previewLines(src string, w int) []string {
	t := m.th
	var out []string
	code, lang := false, ""
	for _, l := range strings.Split(strings.ReplaceAll(src, "\r", ""), "\n") {
		if strings.HasPrefix(l, "```") {
			code, lang = !code, strings.TrimSpace(strings.TrimPrefix(l, "```"))
			continue
		}
		l = strings.ReplaceAll(l, "\t", "    ")
		if code {
			st := t.Fg(t.Text)
			switch {
			case lang == "diff" && strings.HasPrefix(l, "+"):
				st = t.Fg(t.Ok)
			case lang == "diff" && strings.HasPrefix(l, "-"):
				st = t.Fg(t.Err)
			case strings.HasPrefix(l, "@@"), strings.HasPrefix(strings.TrimSpace(l), "//"):
				st = t.Fg(t.Muted)
			}
			out = append(out, st.Render(ansi.Truncate(l, w, "…")))
			continue
		}
		switch s := strings.TrimSpace(l); {
		case s == "":
			out = append(out, "")
		case strings.HasPrefix(s, "#"):
			out = append(out, t.Fg(t.Strong).Bold(true).Render(strings.TrimLeft(s, "# ")))
		case strings.HasPrefix(s, "!["):
			alt, _, _ := strings.Cut(strings.TrimPrefix(s, "!["), "]")
			out = append(out, t.Fg(t.Muted).Render("[image] "+alt))
		default:
			for _, x := range strings.Split(ansi.Wrap(s, w, ""), "\n") {
				out = append(out, t.Fg(t.Text).Render(x))
			}
		}
	}
	return out
}
