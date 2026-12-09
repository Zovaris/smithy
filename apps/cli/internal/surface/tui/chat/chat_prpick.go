package chat

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

// prPickAPI is the /pr picker's part of the daemon: the repo's PRs, and one of them by number.
type prPickAPI interface {
	PRs(ctx context.Context, session string) (api.PRList, error)
	PROf(ctx context.Context, session string, number int, commit string, refresh bool) (api.PRView, error)
}

// prPick is the picker over /pr: the folder's repo's open PRs, then its recently merged ones.
type prPick struct {
	list     []api.PRSummary
	github   string
	err      string
	loading  bool
	sel, top int
}

type prListMsg struct {
	session string
	list    api.PRList
	err     error
}

func prListFetch(a prPickAPI, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := a.PRs(ctx, id)
		return prListMsg{session: id, list: l, err: err}
	}
}

// openPRArg is /pr [number]: the folder's branch, or PR number of its repo.
func (m chatView) openPRArg(arg string) (tea.Model, tea.Cmd) {
	arg = strings.TrimPrefix(strings.TrimSpace(arg), "#")
	if arg == "" {
		return m.openPR()
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n <= 0 {
		m.system("/pr takes a PR number, like /pr 42")
		return m, nil
	}
	return m.openPRNumber(n)
}

// openPRNumber shows PR n of the folder's repo in /pr.
func (m chatView) openPRNumber(n int) (tea.Model, tea.Cmd) {
	a, ok := m.cfg.(prAPI)
	if _, pick := m.cfg.(prPickAPI); !ok || !pick {
		m.system("/pr needs a daemon this chat can reach")
		return m, nil
	}
	id := m.gitRoot()
	back := overlayNone
	if m.prv != nil && m.overlay == overlayPR {
		back = m.prv.back
	}
	m.prv = &prState{session: id, number: n, diffs: map[int]*api.PRFileDiff{}, asked: map[int]bool{}, picked: true, loading: true, back: back}
	m.overlay = overlayPR
	return m, prFetch(a, id, n, "", false)
}

// openPick opens the picker over /pr and reads the PR list.
func (m chatView) openPick() tea.Cmd {
	p := m.prv
	a, ok := m.cfg.(prPickAPI)
	if p == nil || !ok {
		return nil
	}
	p.picked = true
	p.pick = &prPick{loading: true}
	return prListFetch(a, p.session)
}

func (m chatView) pickUpdate(msg prListMsg) (tea.Model, tea.Cmd) {
	p := m.prv
	if p == nil || p.pick == nil || msg.session != p.session {
		return m, nil
	}
	k := p.pick
	k.loading = false
	if msg.err != nil {
		k.err = msg.err.Error()
	} else {
		k.list, k.github = msg.list.PRs, msg.list.GitHub
	}
	m.ver++
	return m, nil
}

func (m chatView) pickKey(k string) (tea.Model, tea.Cmd) {
	p := m.prv
	pk := p.pick
	h := m.prBodyH()
	switch k {
	case "esc", "q":
		p.pick = nil
		if p.view == nil || len(p.view.Files) == 0 && p.view.PR == nil {
			m.overlay, p.back = p.back, overlayNone
		}
	case "up", "k":
		pk.sel = max(pk.sel-1, 0)
	case "down", "j":
		pk.sel = min(pk.sel+1, max(len(pk.list)-1, 0))
	case "pgup":
		pk.sel = max(pk.sel-h, 0)
	case "pgdown", "space":
		pk.sel = min(pk.sel+h, max(len(pk.list)-1, 0))
	case "enter":
		if pk.sel < len(pk.list) {
			return m.openPRNumber(pk.list[pk.sel].Number)
		}
	case "r":
		return m, m.openPick()
	}
	return m, nil
}

var (
	enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}
	upKey    = tea.KeyPressMsg{Code: tea.KeyUp}
	downKey  = tea.KeyPressMsg{Code: tea.KeyDown}
)

// prClick is a left click in /pr: a PR of the picker reviews it; an item of the left list
// (file, commit, check) does what enter does on it.
func (m chatView) prClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	p := m.prv
	if p == nil {
		return m, nil
	}
	r, rx := msg.Y-p.gy-2, msg.X-p.gx
	if r < 0 || r >= m.prBodyH() || rx < 0 || rx >= m.prBoxW() {
		return m, nil
	}
	if pk := p.pick; pk != nil {
		if j := pk.top + r; j < len(pk.list) {
			pk.sel = j
			return m.pickKey("enter")
		}
		return m, nil
	}
	if rx >= m.prListW() || p.finding {
		p.list = false
		return m, nil
	}
	top := 0
	if p.list && p.sel >= m.prBodyH() {
		top = p.sel - m.prBodyH() + 1
	}
	if j := top + r; j < len(p.items()) {
		p.list, p.sel = true, j
		return m.prKey(enterKey)
	}
	return m, nil
}

// prWheel scrolls what is under the pointer in /pr: the picker, the list or the diff.
func (m chatView) prWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	p := m.prv
	if p == nil {
		return m, nil
	}
	key := map[tea.MouseButton]tea.KeyPressMsg{tea.MouseWheelUp: upKey, tea.MouseWheelDown: downKey}
	k, ok := key[msg.Button]
	if !ok {
		return m, nil
	}
	if p.pick == nil {
		p.list = msg.X-p.gx < m.prListW()
	}
	var n tea.Model = m
	var cmds []tea.Cmd
	for range 3 {
		var c tea.Cmd
		n, c = n.(chatView).prKey(k)
		cmds = append(cmds, c)
	}
	return n, tea.Batch(cmds...)
}

// pickRows draws the picker w cells wide and h rows high.
func (m chatView) pickRows(w, h int) []string {
	t := m.th
	pk := m.prv.pick
	out := make([]string, h)
	switch {
	case pk.loading:
		out[0] = "  " + t.Fg(t.Muted).Render("reading the repo's PRs…")
		return out
	case pk.err != "":
		out[0] = "  " + t.Fg(t.Err).Render("can't list PRs: "+pk.err)
		return out
	case len(pk.list) == 0:
		msg := "no open or recently merged PRs"
		if pk.github != "" {
			msg = pk.github
		}
		out[0] = "  " + t.Fg(t.Muted).Render(msg)
		return out
	}
	if pk.sel < pk.top {
		pk.top = pk.sel
	}
	if pk.sel >= pk.top+h {
		pk.top = pk.sel - h + 1
	}
	for i := range h {
		j := pk.top + i
		if j >= len(pk.list) {
			break
		}
		pr := pk.list[j]
		state, c := strings.ToLower(pr.State), t.Ok
		switch {
		case pr.Draft:
			state, c = "draft", t.Muted
		case pr.State == "MERGED":
			c = t.Info
		case pr.State == "CLOSED":
			c = t.Err
		}
		num := t.Fg(t.Strong).Bold(true).Render(fmt.Sprintf("#%-5d", pr.Number))
		right := t.Fg(t.Dim).Render(pr.Head+" → "+pr.Base) + "  " + t.Fg(c).Render(fmt.Sprintf("%-6s", state)) + " " + t.Fg(t.Muted).Render(pr.Author) + " "
		title := ansi.Truncate(pr.Title, max(w-ansi.StringWidth(right)-12, 10), "…")
		line := spread("  "+num+" "+t.Fg(t.Text).Render(title), right, w)
		if j == pk.sel {
			line = fill(on(t.Focus), w, line)
		}
		out[i] = line
	}
	return out
}
