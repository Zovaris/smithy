package chat

import (
	"path"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// fileMarkdown draws a markdown file in /files; tests swap it.
var fileMarkdown = kit.Markdown

// mdFileLines is how much of a markdown file /files renders (the daemon's window cap).
const mdFileLines = 2000

type fileMDMsg struct {
	session, path string
	width         int
	lines         []string
	note          string
}

// isMD reports a file /files opens rendered: .md and .markdown.
func isMD(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// filesDims is /files' box at the screen size: its width, the tree's and the pane's widths and
// the body rows.
func filesDims(w, h int) (bw, tw, pw, body int) {
	bw = max(w-4, 40)
	bh := max(h-4, 8)
	tw = min(max(bw/3, 18), 40)
	return bw, tw, bw - tw - 1, bh - 3
}

// renderMD reads the head of markdown file p and draws it at the pane's width off the UI loop.
func (m chatView) renderMD(a filesAPI, t *fileTab) tea.Cmd {
	_, _, pw, _ := filesDims(m.width, m.height)
	w := max(pw-2, 20)
	t.mdW, t.mdBusy = w, true
	th, id, p := m.th, m.explorer.session, t.path
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		win, err := a.File(ctx, id, p, 0, mdFileLines, false)
		if err != nil || win.Notice != "" {
			return fileMDMsg{session: id, path: p, width: w}
		}
		out, _ := fileMarkdown(th, strings.Join(win.Lines, "\n"), w)
		msg := fileMDMsg{session: id, path: p, width: w, lines: strings.Split(strings.TrimRight(out, "\n"), "\n")}
		if win.Total > len(win.Lines) {
			msg.note = "the first " + strconv.Itoa(len(win.Lines)) + " lines are rendered; m shows the whole source"
		}
		return msg
	}
}

// mdShown reports whether tab t draws its rendered markdown now.
func (t *fileTab) mdShown() bool {
	return t.md && !t.showDiff && t.mdLines != nil
}

// toggleMD flips a markdown tab between rendered and source, rendering on first use.
func (m chatView) toggleMD(a filesAPI, t *fileTab) tea.Cmd {
	if !isMD(t.path) {
		return nil
	}
	t.md, t.showDiff = !t.md, false
	if t.md && t.mdLines == nil && !t.mdBusy {
		return m.renderMD(a, t)
	}
	return nil
}
