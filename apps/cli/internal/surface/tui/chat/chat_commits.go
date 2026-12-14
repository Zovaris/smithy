package chat

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

// commitsAPI is what /commits reads from the daemon; every call is a read. A commit's diff is
// read through prAPI and drawn by /pr's view.
type commitsAPI interface {
	prAPI
	Commits(ctx context.Context, session string, q api.CommitQuery) (api.CommitLog, error)
	CommitRefs(ctx context.Context, session string) (api.CommitRefs, error)
	Commit(ctx context.Context, session, sha string) (api.CommitDetail, error)
}

const commitsPage = 100

// commitsState is /commits: the session repo's log, read-only, a page at a time; a commit opens
// in /pr's diff view (prState.fixed).
type commitsState struct {
	session  string
	ref      string
	path     string
	text     string
	log      []api.CommitRow
	more     bool
	loading  bool
	gen      int // bumped when the query changes; older pages are dropped
	err      string
	notice   string
	note     string
	sel, top int
	input    string // "path", "text" or "ref" while typing
	typed    string
	refs     *api.CommitRefs
	pick     int
}

type (
	commitsMsg struct {
		session string
		gen     int
		log     api.CommitLog
		err     error
	}
	commitRefsMsg struct {
		session string
		refs    api.CommitRefs
		err     error
	}
	commitMsg struct {
		session string
		toPR    bool
		d       api.CommitDetail
		err     error
	}
)

func (m chatView) openCommits() (tea.Model, tea.Cmd) {
	id := m.gitRoot()
	a, ok := m.cfg.(commitsAPI)
	if !ok {
		m.system("/commits needs a daemon this chat can reach")
		return m, nil
	}
	if m.commits == nil || m.commits.session != id {
		m.commits = &commitsState{session: id}
	}
	m.overlay = overlayCommits
	return m, m.commitsReload(a)
}

func (m chatView) commitsReload(a commitsAPI) tea.Cmd {
	c := m.commits
	c.gen++
	c.log, c.more, c.sel, c.top, c.err, c.notice = nil, false, 0, 0, "", ""
	return m.commitsFetch(a)
}

func (m chatView) commitsFetch(a commitsAPI) tea.Cmd {
	c := m.commits
	c.loading = true
	id, gen := c.session, c.gen
	q := api.CommitQuery{Ref: c.ref, Path: c.path, Text: c.text, Skip: len(c.log), Limit: commitsPage}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		lg, err := a.Commits(ctx, id, q)
		return commitsMsg{session: id, gen: gen, log: lg, err: err}
	}
}

func commitRefs(a commitsAPI, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := a.CommitRefs(ctx, id)
		return commitRefsMsg{session: id, refs: r, err: err}
	}
}

func commitDetail(a commitsAPI, id, sha string, toPR bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		d, err := a.Commit(ctx, id, sha)
		return commitMsg{session: id, toPR: toPR, d: d, err: err}
	}
}

// commitsUpdate folds a daemon answer into /commits; ok is false for other messages.
func (m chatView) commitsUpdate(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	c := m.commits
	if c == nil {
		return m, nil, false
	}
	switch msg := msg.(type) {
	case commitsMsg:
		if msg.session != c.session || msg.gen != c.gen {
			return m, nil, true
		}
		c.loading = false
		if msg.err != nil {
			c.err = msg.err.Error()
			break
		}
		c.log = append(c.log, msg.log.Commits...)
		c.more, c.notice = msg.log.More, msg.log.Notice
	case commitRefsMsg:
		if msg.session != c.session {
			return m, nil, true
		}
		if msg.err != nil {
			c.note = "can't read the branches: " + msg.err.Error()
			break
		}
		r := msg.refs
		c.refs = &r
	case commitMsg:
		if msg.session != c.session || m.overlay != overlayCommits {
			return m, nil, true
		}
		if msg.err != nil {
			c.note = "can't read the commit: " + msg.err.Error()
			break
		}
		if msg.toPR {
			return m.commitPR(msg.d)
		}
		return m.commitOpen(msg.d)
	default:
		return m, nil, false
	}
	m.ver++
	return m, m.commitsNeed(), true
}

// commitsNeed asks for the next page when the cursor nears the end of what is loaded.
func (m chatView) commitsNeed() tea.Cmd {
	c := m.commits
	a, ok := m.cfg.(commitsAPI)
	if c == nil || !ok || !c.more || c.loading || c.sel < len(c.log)-m.prBodyH() {
		return nil
	}
	return m.commitsFetch(a)
}

// commitOpen shows the commit in /pr's view: its message on top, then every file's diff.
func (m chatView) commitOpen(d api.CommitDetail) (tea.Model, tea.Cmd, bool) {
	v := &api.PRView{Head: d.SHA, BaseSHA: d.SHA, Files: d.Files}
	m.prv = &prState{session: m.commits.session, view: v, commit: d.SHA, key: d.SHA, fixed: &d,
		diffs: map[int]*api.PRFileDiff{}, asked: map[int]bool{}, back: overlayCommits}
	m.overlay = overlayPR
	m.ver++
	return m, m.prNeed(), true
}

// commitPR jumps from a commit to its PR: /pr when it is the session's, else the browser.
func (m chatView) commitPR(d api.CommitDetail) (tea.Model, tea.Cmd, bool) {
	switch {
	case d.SessionPR:
		if m.prv != nil && m.prv.fixed != nil {
			m.prv = nil
		}
		n, cmd := m.openPR()
		v := n.(chatView)
		if v.prv != nil && v.overlay == overlayPR {
			v.prv.back = overlayCommits
		}
		return v, cmd, true
	case d.PRURL != "":
		return m, m.openLink(d.PRURL), true
	case d.PR > 0:
		m.commits.note = "names PR #" + strconv.Itoa(d.PR) + ", but the repo is unknown without the session's own PR"
	default:
		m.commits.note = "no PR found for " + d.Short
	}
	m.ver++
	return m, nil, true
}

// refItems is the ref picker's list, filtered by what was typed: local, remote, tags.
func (c *commitsState) refItems() []string {
	out := []string{""}
	if c.refs == nil {
		return out
	}
	q := strings.ToLower(c.typed)
	for _, group := range [][]string{c.refs.Local, c.refs.Remote, c.refs.Tags} {
		for _, r := range group {
			if strings.Contains(strings.ToLower(r), q) {
				out = append(out, r)
			}
		}
	}
	if q != "" {
		out = out[1:]
	}
	return out
}

func (m chatView) commitsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := m.commits
	a, ok := m.cfg.(commitsAPI)
	if c == nil || !ok {
		m.overlay = overlayNone
		return m, nil
	}
	k := msg.String()
	m.ver++
	c.note = ""
	h := m.prBodyH()
	if c.input != "" {
		switch k {
		case "esc":
			c.input = ""
			return m, nil
		case "enter":
			in := c.input
			c.input = ""
			switch in {
			case "path":
				c.path = strings.TrimPrefix(strings.TrimSpace(c.typed), "./")
			case "text":
				c.text = strings.TrimSpace(c.typed)
			case "ref":
				items := c.refItems()
				if c.pick >= len(items) {
					return m, nil
				}
				c.ref = items[c.pick]
			}
			return m, m.commitsReload(a)
		case "up", "ctrl+p":
			c.pick = max(c.pick-1, 0)
		case "down", "ctrl+n":
			c.pick = min(c.pick+1, max(len(c.refItems())-1, 0))
		case "backspace":
			if c.typed != "" {
				_, n := utf8.DecodeLastRuneInString(c.typed)
				c.typed = c.typed[:len(c.typed)-n]
				c.pick = 0
			}
		default:
			if t := msg.Text; t != "" && !strings.ContainsAny(t, "\n\r\t") {
				c.typed += t
				c.pick = 0
			}
		}
		return m, nil
	}
	n := len(c.log)
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		return m, nil
	case "up", "k":
		c.sel--
	case "down", "j":
		c.sel++
	case "pgup", "ctrl+u":
		c.sel -= h
	case "pgdown", "ctrl+d", "space":
		c.sel += h
	case "g", "home":
		c.sel = 0
	case "G", "end":
		c.sel = n - 1
	case "b":
		c.input, c.typed, c.pick = "ref", "", 0
		return m, commitRefs(a, c.session)
	case "f":
		c.input, c.typed = "path", c.path
		return m, nil
	case "/":
		c.input, c.typed = "text", c.text
		return m, nil
	case "x":
		c.ref, c.path, c.text = "", "", ""
		return m, m.commitsReload(a)
	case "r":
		return m, m.commitsReload(a)
	case "enter", "o", "p":
		if c.sel < n {
			return m, commitDetail(a, c.session, c.log[c.sel].SHA, k == "p")
		}
		return m, nil
	}
	c.sel = max(min(c.sel, n-1), 0)
	c.follow(h)
	return m, m.commitsNeed()
}

func (c *commitsState) follow(h int) {
	if c.sel < c.top {
		c.top = c.sel
	}
	if c.sel >= c.top+h {
		c.top = c.sel - h + 1
	}
}

// commitsOrigin is where the box's first list row sits on the screen.
func (m chatView) commitsOrigin() (x, y int) {
	box := m.prBodyH() + 4
	y = max(min(m.height*120/800, m.height-box-1), 1)
	return (m.width - m.prBoxW()) / 2, y + 2
}

// commitsClick selects the clicked row; a click on the selected row opens it.
func (m chatView) commitsClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	c := m.commits
	a, ok := m.cfg.(commitsAPI)
	if c == nil || !ok || c.input != "" || msg.Button != tea.MouseLeft {
		return m, nil
	}
	x, y := m.commitsOrigin()
	i := msg.Y - y
	if msg.X < x || msg.X >= x+m.prBoxW() || i < 0 || i >= m.prBodyH() || c.top+i >= len(c.log) {
		return m, nil
	}
	m.ver++
	if c.top+i == c.sel {
		return m, commitDetail(a, c.session, c.log[c.sel].SHA, false)
	}
	c.sel = c.top + i
	return m, m.commitsNeed()
}

// commitsWheel moves the selection three rows a notch.
func (m chatView) commitsWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	c := m.commits
	if c == nil || c.input != "" {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		c.sel -= 3
	case tea.MouseWheelDown:
		c.sel += 3
	default:
		return m, nil
	}
	m.ver++
	c.sel = max(min(c.sel, len(c.log)-1), 0)
	c.follow(m.prBodyH())
	return m, m.commitsNeed()
}

// commitsBox draws /commits over the screen: the query on top, the log, the keys.
func (m chatView) commitsBox(screen []string, w, h int) []string {
	t := m.th
	c := m.commits
	bw := m.prBoxW()
	body := m.prBodyH()
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	ref := c.ref
	if ref == "" {
		ref = "HEAD"
	}
	title := " Commits  " + t.Fg(t.Surface).Bold(true).Render(ref)
	out := []string{fill(on(t.Accent), bw, spread(t.Fg(t.Surface).Bold(true).Render(title), t.Fg(t.Surface).Render("read-only  esc  "), bw))}
	out = append(out, row(" "+ansi.Truncate(m.commitsStatus(), bw-2, "…")))
	var lines []string
	if c.input == "ref" {
		lines = m.commitsPicker(bw, body)
	} else {
		lines = m.commitsList(bw, body)
	}
	for _, l := range lines {
		out = append(out, row(l))
	}
	out = append(out, row(""), row("  "+m.commitsHint()))
	return m.overBox(screen, out, w)
}

func (m chatView) commitsStatus() string {
	t := m.th
	c := m.commits
	var parts []string
	switch {
	case c.err != "":
		parts = append(parts, t.Fg(t.Err).Render("can't read the history: "+c.err))
	case c.notice != "":
		parts = append(parts, t.Fg(t.Warn).Render(c.notice))
	case c.loading && len(c.log) == 0:
		parts = append(parts, t.Fg(t.Muted).Render("reading…"))
	default:
		n := strconv.Itoa(len(c.log))
		if c.more {
			n += "+"
		}
		parts = append(parts, t.Fg(t.Muted).Render(n+" commit"+plural(len(c.log))))
	}
	if c.path != "" {
		parts = append(parts, t.Fg(t.Accent).Render("path "+c.path))
	}
	if c.text != "" {
		parts = append(parts, t.Fg(t.Accent).Render("text \""+c.text+"\""))
	}
	if c.note != "" {
		parts = append(parts, t.Fg(t.Warn).Render(c.note))
	}
	return strings.Join(parts, t.Fg(t.Dim).Render(" · "))
}

func (m chatView) commitsHint() string {
	t := m.th
	c := m.commits
	switch c.input {
	case "path", "text":
		return t.Fg(t.Accent).Render(c.input+" ") + t.Fg(t.Strong).Render(c.typed) + t.Fg(t.Muted).Render("▏") + "   " + keyHints(t, "enter", "filter", "esc", "cancel")
	case "ref":
		return t.Fg(t.Accent).Render("ref ") + t.Fg(t.Strong).Render(c.typed) + t.Fg(t.Muted).Render("▏") + "   " + keyHints(t, "↑↓", "move", "enter", "show", "esc", "cancel")
	}
	return keyHints(t, "j/k", "move", "enter", "open", "p", "pr", "b", "ref", "f", "path", "/", "text", "x", "clear", "r", "reload", "esc", "close")
}

// commitRefColor tones a decoration: HEAD, a tag, a remote or a local branch.
func (m chatView) commitRef(r string) string {
	t := m.th
	switch {
	case strings.HasPrefix(r, "HEAD"):
		return t.Fg(t.Accent).Bold(true).Render(r)
	case strings.HasPrefix(r, "tag: "):
		return t.Fg(t.Warn).Render(r)
	case strings.Contains(r, "/"):
		return t.Fg(t.Info).Render(r)
	}
	return t.Fg(t.Ok).Render(r)
}

func (m chatView) commitsList(w, h int) []string {
	t := m.th
	c := m.commits
	out := make([]string, h)
	if len(c.log) == 0 {
		if !c.loading && c.err == "" && c.notice == "" {
			out[0] = "  " + t.Fg(t.Muted).Render("no commits match")
		}
		return out
	}
	c.follow(h)
	gw := 1
	for _, r := range c.log[c.top:min(c.top+h, len(c.log))] {
		gw = min(max(gw, ansi.StringWidth(r.Graph)), 24)
	}
	now := time.Now()
	if m.clock != nil {
		now = m.clock()
	}
	for i := range h {
		j := c.top + i
		if j >= len(c.log) {
			if j == len(c.log) && c.loading {
				out[i] = "  " + t.Fg(t.Muted).Render("reading…")
			}
			break
		}
		r := c.log[j]
		age := ""
		if at, err := time.Parse(time.RFC3339, r.Date); err == nil {
			age = ago(now.Sub(at))
		}
		right := t.Fg(t.Muted).Render(ansi.Truncate(r.Author, 18, "…")) + " " + t.Fg(t.Dim).Render(padW(age, 9)) + " "
		left := " " + t.Fg(t.Accent).Render(r.Short) + " " + m.commitSig(r.Sig) + " " + t.Fg(t.Muted).Render(padW(ansi.Truncate(r.Graph, gw, ""), gw)) + " "
		for _, ref := range r.Refs {
			left += t.Fg(t.Dim).Render("(") + m.commitRef(ref) + t.Fg(t.Dim).Render(") ")
		}
		room := w - ansi.StringWidth(left) - ansi.StringWidth(right) - 1
		left += t.Fg(t.Text).Render(ansi.Truncate(r.Subject, max(room, 1), "…"))
		line := spread(left, right, w)
		if j == c.sel {
			line = t.Fg(t.Accent).Bold(true).Render("▌") + fill(on(t.Focus), w-1, ansi.Cut(line, 1, w))
		}
		out[i] = line
	}
	return out
}

func (m chatView) commitsPicker(w, h int) []string {
	t := m.th
	c := m.commits
	out := make([]string, h)
	if c.refs == nil {
		out[0] = "  " + t.Fg(t.Muted).Render("reading the branches…")
		return out
	}
	items := c.refItems()
	top := max(c.pick-h+1, 0)
	for i := range h {
		j := top + i
		if j >= len(items) {
			break
		}
		name, kind := items[j], "branch"
		switch {
		case name == "":
			name, kind = "HEAD", "checked out: "+c.refs.Head
		case slices.Contains(c.refs.Tags, name):
			kind = "tag"
		case slices.Contains(c.refs.Remote, name):
			kind = "remote"
		}
		line := spread("  "+t.Fg(t.Text).Render(ansi.Truncate(name, w-24, "…")), t.Fg(t.Muted).Render(kind)+" ", w)
		if j == c.pick {
			line = fill(on(t.Focus), w, line)
		}
		out[i] = line
	}
	return out
}

func padW(s string, n int) string {
	if w := ansi.StringWidth(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}

// commitSig is a one-column mark for a commit's signature: signed, bad, unknown, or blank when
// unsigned.
func (m chatView) commitSig(sig string) string {
	t := m.th
	switch sig {
	case "signed":
		return t.Fg(t.Ok).Render("✓")
	case "bad":
		return t.Fg(t.Err).Render("✗")
	case "unknown":
		return t.Fg(t.Dim).Render("?")
	}
	return " "
}
