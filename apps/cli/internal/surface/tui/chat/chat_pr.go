package chat

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

// prAPI is what /pr reads from the daemon; every call is a read.
type prAPI interface {
	PR(ctx context.Context, session, commit string, refresh bool) (api.PRView, error)
	PRDiff(ctx context.Context, session, base, head, commit string, offset, limit int) (api.PRDiffPage, error)
}

const prDiffPage = 20

// prState is /pr: the open session's branch against its base, read-only. Every file's diff
// sits in one scroll (loaded a page of files at a time as it comes into view), review threads
// under their line; the list on the left is the files, the commits (one filters the diff) and
// the checks.
type prState struct {
	session  string
	view     *api.PRView
	err      string
	loading  bool
	stale    bool // the session's changes moved: read the view again
	commit   string
	key      string // base, head and commit the loaded diffs belong to
	diffs    map[int]*api.PRFileDiff
	asked    map[int]bool
	rv       int
	cache    []prRow
	cacheKey string
	cur, top int
	split    bool
	resolved bool // resolved threads open
	list     bool // the left list has the keys
	sel      int
	finding  bool
	find     string
	search   string
	note     string
	pending  int // a search waiting for every file's diff: its step
	pendHere bool
	back     chatOverlay       // where esc goes back to (/plans opened it)
	number   int               // a PR picked by number, 0 for the folder's branch
	pick     *prPick           // the PR picker, over the view
	picked   bool              // the picker opened once already: no PR does not open it again
	gx, gy   int               // where the box was drawn, for the mouse
	fixed    *api.CommitDetail // /commits opened one commit: its message on top, no branch or PR
}

type prRowKind int

const (
	prFileRow prRowKind = iota
	prHunkRow
	prLineRow
	prPairRow
	prMetaRow
	prThreadRow
	prNoteRow
	prMsgRow
)

type prRow struct {
	kind     prRowKind
	file     int
	text     string
	pair     [2]string
	old, new int
	open     bool // a thread row of an unresolved thread
}

// prItem is one row of the left list: a file, a commit ("" is every commit) or a check.
type prItem struct {
	kind  string // head, file, commit, check
	index int
	text  string
}

type (
	prViewMsg struct {
		session, commit string
		number          int
		view            api.PRView
		err             error
	}
	prDiffMsg struct {
		session, key string
		page         api.PRDiffPage
		err          error
	}
)

func (m chatView) openPR() (tea.Model, tea.Cmd) {
	id := m.gitRoot()
	a, ok := m.cfg.(prAPI)
	if !ok {
		m.system("/pr needs a daemon this chat can reach")
		return m, nil
	}
	if m.prv == nil || m.prv.session != id || m.prv.number != 0 || m.prv.fixed != nil {
		m.prv = &prState{session: id, diffs: map[int]*api.PRFileDiff{}, asked: map[int]bool{}}
	}
	m.overlay = overlayPR
	m.prv.loading, m.prv.back, m.prv.picked, m.prv.pick = true, overlayNone, false, nil
	return m, prFetch(a, id, 0, m.prv.commit, false)
}

// openPRByURL is the jump into /pr from a PR link (a plan's task): the session whose branch
// has that PR opens on it, and esc goes back to back; with none, the PR opens in the browser.
func (m chatView) openPRByURL(u string, back chatOverlay) (tea.Model, tea.Cmd) {
	for _, s := range m.sessions {
		if s.changes != nil && s.changes.PR != nil && s.changes.PR.URL == u {
			if s.id != m.current {
				m.open(s.id)
			}
			n, cmd := m.openPR()
			if v := n.(chatView); v.prv != nil {
				v.prv.back = back
				return v, cmd
			}
			return n, cmd
		}
	}
	m.system("no open session works on " + u + "; opening it in the browser")
	return m, m.openLink(u)
}

// prFetch reads the view: the folder's branch, or PR number of its repo when number > 0.
func prFetch(a prAPI, id string, number int, commit string, refresh bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		var v api.PRView
		var err error
		if pa, ok := a.(prPickAPI); ok && number > 0 {
			v, err = pa.PROf(ctx, id, number, commit, refresh)
		} else {
			v, err = a.PR(ctx, id, commit, refresh)
		}
		return prViewMsg{session: id, number: number, commit: commit, view: v, err: err}
	}
}

func prPage(a prAPI, id string, v *api.PRView, commit, key string, page int) tea.Cmd {
	base, head := v.BaseSHA, v.Head
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		p, err := a.PRDiff(ctx, id, base, head, commit, page*prDiffPage, prDiffPage)
		return prDiffMsg{session: id, key: key, page: p, err: err}
	}
}

// prUpdate folds a daemon answer into /pr; ok is false for other messages.
func (m chatView) prUpdate(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	p := m.prv
	if p == nil {
		return m, nil, false
	}
	switch msg := msg.(type) {
	case prViewMsg:
		if msg.session != p.session || msg.commit != p.commit || msg.number != p.number {
			return m, nil, true
		}
		p.loading = false
		if msg.err != nil {
			p.err = msg.err.Error()
			break
		}
		p.err = ""
		v := msg.view
		p.view = &v
		if key := v.BaseSHA + v.Head + p.commit + strconv.Itoa(len(v.Files)); key != p.key {
			p.key, p.diffs, p.asked = key, map[int]*api.PRFileDiff{}, map[int]bool{}
		}
		p.rv++
		if v.PR == nil && p.number == 0 && !p.picked && v.Notice == "" && v.GitHub == "" {
			m.ver++
			return m, tea.Batch(m.openPick(), m.prNeed()), true
		}
	case prDiffMsg:
		if msg.session != p.session || msg.key != p.key {
			return m, nil, true
		}
		if msg.err != nil {
			p.note = "can't read the diff: " + msg.err.Error()
			break
		}
		for i, f := range msg.page.Files {
			p.diffs[msg.page.Offset+i] = &f
		}
		p.rv++
		if p.pending != 0 && len(p.diffs) >= len(p.view.Files) {
			m.prSearch(p.pending, p.pendHere)
		}
	default:
		return m, nil, false
	}
	m.ver++
	return m, m.prNeed(), true
}

// prPoll reads the view again when the session's changes moved while /pr is open.
func (m chatView) prPoll() tea.Cmd {
	p := m.prv
	if p == nil || m.overlay != overlayPR || !p.stale || p.loading || p.fixed != nil {
		return nil
	}
	a, ok := m.cfg.(prAPI)
	if !ok {
		return nil
	}
	p.stale, p.loading = false, true
	return prFetch(a, p.session, p.number, p.commit, false)
}

// prNeed asks for the diff pages of the files around the cursor that are not loaded.
func (m chatView) prNeed() tea.Cmd {
	p := m.prv
	a, ok := m.cfg.(prAPI)
	if p == nil || p.view == nil || !ok {
		return nil
	}
	rows := p.rows(m)
	h := m.prBodyH()
	var cmds []tea.Cmd
	for i := max(p.top-h, 0); i < min(p.top+2*h, len(rows)); i++ {
		f := rows[i].file
		if f < 0 || p.diffs[f] != nil {
			continue
		}
		if pg := f / prDiffPage; !p.asked[pg] {
			p.asked[pg] = true
			cmds = append(cmds, prPage(a, p.session, p.view, p.commit, p.key, pg))
		}
	}
	return tea.Batch(cmds...)
}

func (m chatView) prBoxW() int  { return max(m.width-4, 40) }
func (m chatView) prListW() int { return min(max(m.prBoxW()/4, 22), 38) }
func (m chatView) prPaneW() int { return m.prBoxW() - m.prListW() - 1 }
func (m chatView) prBodyH() int { return max(max(m.height-4, 8)-4, 1) }

var hunkRe = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)`)

// diffBody is a file's diff without the header lines the file row stands for.
func diffBody(d string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimRight(d, "\n"), "\n") {
		if strings.HasPrefix(l, "diff --git ") || strings.HasPrefix(l, "index ") || strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// rows is the whole scroll: per file its header, its diff (unified or split) and its review
// threads under the line they are on; threads off the diff close the file.
func (p *prState) rows(m chatView) []prRow {
	w := m.prPaneW()
	key := fmt.Sprint(p.rv, p.split, p.resolved, w)
	if key == p.cacheKey {
		return p.cache
	}
	var out []prRow
	if p.view == nil {
		return out
	}
	if d := p.fixed; d != nil {
		out = append(out, prRow{kind: prMsgRow, file: -1, text: d.Subject})
		if d.Body != "" {
			out = append(out, prRow{kind: prMsgRow, file: -1})
			for _, l := range strings.Split(ansi.Wrap(d.Body, max(w-4, 20), ""), "\n") {
				out = append(out, prRow{kind: prMsgRow, file: -1, text: l})
			}
		}
		out = append(out, prRow{kind: prMsgRow, file: -1})
	}
	var threads []api.PRThread
	if p.view.PR != nil {
		threads = p.view.PR.Threads
	}
	for fi, f := range p.view.Files {
		title := f.Status + " " + f.Path
		if f.Old != "" {
			title += " ← " + f.Old
		}
		out = append(out, prRow{kind: prFileRow, file: fi, text: title})
		at := map[string][]int{}
		for ti, th := range threads {
			if th.Path == f.Path {
				k := th.Side + ":" + strconv.Itoa(th.Line)
				at[k] = append(at[k], ti)
			}
		}
		placed := map[int]bool{}
		put := func(side string, n int) {
			for _, ti := range at[side+":"+strconv.Itoa(n)] {
				if !placed[ti] {
					placed[ti] = true
					out = append(out, p.threadRows(threads[ti], fi, w)...)
				}
			}
		}
		d := p.diffs[fi]
		switch {
		case d == nil:
			out = append(out, prRow{kind: prNoteRow, file: fi, text: "reading…"})
		case d.Notice != "":
			out = append(out, prRow{kind: prNoteRow, file: -1, text: d.Notice})
		case strings.TrimSpace(d.Diff) == "":
			out = append(out, prRow{kind: prNoteRow, file: -1, text: "no line changes"})
		case p.split:
			old, nw := 0, 0
			for _, r := range splitDiff(diffBody(d.Diff)) {
				a, b := r[0], r[1]
				switch {
				case strings.HasPrefix(a, "@@"):
					if mm := hunkRe.FindStringSubmatch(a); mm != nil {
						old, _ = strconv.Atoi(mm[1])
						nw, _ = strconv.Atoi(mm[2])
					}
					out = append(out, prRow{kind: prHunkRow, file: -1, text: a})
				case a == b && strings.HasPrefix(a, " "):
					out = append(out, prRow{kind: prPairRow, file: -1, text: a, pair: r, old: old, new: nw})
					put("LEFT", old)
					put("RIGHT", nw)
					old++
					nw++
				case a == b:
					out = append(out, prRow{kind: prMetaRow, file: -1, text: a})
				default:
					row := prRow{kind: prPairRow, file: -1, text: a + "\n" + b, pair: r}
					if strings.HasPrefix(a, "-") {
						row.old = old
						old++
					}
					if strings.HasPrefix(b, "+") {
						row.new = nw
						nw++
					}
					out = append(out, row)
					if row.old > 0 {
						put("LEFT", row.old)
					}
					if row.new > 0 {
						put("RIGHT", row.new)
					}
				}
			}
		default:
			old, nw := 0, 0
			for _, l := range diffBody(d.Diff) {
				switch {
				case strings.HasPrefix(l, "@@"):
					if mm := hunkRe.FindStringSubmatch(l); mm != nil {
						old, _ = strconv.Atoi(mm[1])
						nw, _ = strconv.Atoi(mm[2])
					}
					out = append(out, prRow{kind: prHunkRow, file: -1, text: l})
				case strings.HasPrefix(l, "+"):
					out = append(out, prRow{kind: prLineRow, file: -1, text: l, new: nw})
					put("RIGHT", nw)
					nw++
				case strings.HasPrefix(l, "-"):
					out = append(out, prRow{kind: prLineRow, file: -1, text: l, old: old})
					put("LEFT", old)
					old++
				case strings.HasPrefix(l, " ") || l == "":
					out = append(out, prRow{kind: prLineRow, file: -1, text: l, old: old, new: nw})
					put("LEFT", old)
					put("RIGHT", nw)
					old++
					nw++
				default:
					out = append(out, prRow{kind: prMetaRow, file: -1, text: l})
				}
			}
		}
		for ti, th := range threads {
			if th.Path == f.Path && !placed[ti] {
				out = append(out, p.threadRows(th, fi, w)...)
			}
		}
	}
	p.cache, p.cacheKey = out, key
	return out
}

// threadRows draws one review thread: a resolved one is a single line until t opens them.
func (p *prState) threadRows(th api.PRThread, fi, w int) []prRow {
	state := "open"
	switch {
	case th.Resolved:
		state = "resolved"
	case th.Outdated:
		state = "outdated"
	}
	where := "line " + strconv.Itoa(th.Line)
	if th.Side == "LEFT" {
		where = "old " + where
	}
	if th.Resolved && !p.resolved {
		who := ""
		if len(th.Comments) > 0 {
			who = " · " + th.Comments[0].Author
		}
		return []prRow{{kind: prThreadRow, file: -1, text: "✓ resolved · " + where + who + " · " + strconv.Itoa(len(th.Comments)) + " comment" + plural(len(th.Comments)), new: th.Line}}
	}
	out := []prRow{{kind: prThreadRow, file: -1, text: state + " thread · " + where, open: !th.Resolved, new: th.Line}}
	for _, c := range th.Comments {
		out = append(out, prRow{kind: prThreadRow, file: -1, text: c.Author + dateOf(c.At), open: !th.Resolved, new: th.Line})
		for _, l := range strings.Split(ansi.Wrap(strings.TrimSpace(c.Body), max(w-12, 20), ""), "\n") {
			out = append(out, prRow{kind: prThreadRow, file: -1, text: "  " + l, open: !th.Resolved, new: th.Line})
		}
	}
	return out
}

func dateOf(at string) string {
	if len(at) >= 10 {
		return "  " + at[:10]
	}
	return ""
}

// fileOf is the file the row at i belongs to: the last file row at or above it.
func fileOf(rows []prRow, i int) int {
	for ; i >= 0; i-- {
		if i < len(rows) && rows[i].kind == prFileRow {
			return rows[i].file
		}
	}
	return -1
}

// items is the left list: the files, the checks, every commit.
func (p *prState) items() []prItem {
	var out []prItem
	if p.view == nil {
		return out
	}
	v := p.view
	out = append(out, prItem{kind: "head", text: "Files " + strconv.Itoa(len(v.Files))})
	for i, f := range v.Files {
		out = append(out, prItem{kind: "file", index: i, text: f.Status + " " + f.Path})
	}
	if v.PR != nil && len(v.PR.Checks) > 0 {
		out = append(out, prItem{kind: "head", text: "Checks " + strconv.Itoa(len(v.PR.Checks))})
		for i, c := range v.PR.Checks {
			out = append(out, prItem{kind: "check", index: i, text: c.Name})
		}
	}
	if p.fixed != nil {
		return out
	}
	out = append(out, prItem{kind: "head", text: "Commits " + strconv.Itoa(len(v.Commits))}, prItem{kind: "commit", index: -1, text: "all commits"})
	for i, c := range v.Commits {
		out = append(out, prItem{kind: "commit", index: i, text: c.Short + " " + c.Subject})
	}
	return out
}

func (p *prState) follow(h int) {
	if p.cur < p.top {
		p.top = p.cur
	}
	if p.cur >= p.top+h {
		p.top = p.cur - h + 1
	}
}

func (m chatView) prKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.prv
	a, ok := m.cfg.(prAPI)
	if p == nil || !ok {
		m.overlay = overlayNone
		return m, nil
	}
	k := msg.String()
	m.ver++
	p.note = ""
	if p.pick != nil {
		return m.pickKey(k)
	}
	if k == "p" && !p.finding {
		if _, ok := m.cfg.(prPickAPI); ok {
			return m, m.openPick()
		}
	}
	if p.finding {
		switch k {
		case "esc":
			p.finding = false
		case "enter":
			p.finding, p.search = false, p.find
			return m, m.prSearch(1, true)
		case "backspace":
			if p.find != "" {
				p.find = p.find[:len(p.find)-1]
			}
		default:
			if t := msg.Text; t != "" && !strings.ContainsAny(t, "\n\r\t") {
				p.find += t
			}
		}
		return m, nil
	}
	rows := p.rows(m)
	h := m.prBodyH()
	switch k {
	case "esc", "q":
		if p.list && k == "esc" {
			p.list = false
			return m, nil
		}
		m.overlay, p.back = p.back, overlayNone
		return m, nil
	case "tab":
		p.list = !p.list
		return m, nil
	case "p", "r", "c":
		if p.fixed == nil {
			break
		}
		if k == "p" {
			d := *p.fixed
			n, cmd, _ := m.commitPR(d)
			v := n.(chatView)
			if v.overlay == overlayPR && v.prv == p && v.commits != nil {
				p.note, v.commits.note = v.commits.note, ""
			}
			return v, cmd
		}
		return m, nil
	}
	switch k {
	case "c":
		p.list = true
		for i, it := range p.items() {
			if it.kind == "commit" {
				p.sel = i
				break
			}
		}
		return m, nil
	case "r":
		p.loading = true
		return m, prFetch(a, p.session, p.number, p.commit, true)
	case "t":
		p.resolved = !p.resolved
		return m, nil
	}
	if p.list {
		items := p.items()
		switch k {
		case "up", "k":
			p.sel = max(p.sel-1, 0)
		case "down", "j":
			p.sel = min(p.sel+1, max(len(items)-1, 0))
		case "g", "home":
			p.sel = 0
		case "G", "end":
			p.sel = max(len(items)-1, 0)
		case "enter":
			if p.sel >= len(items) {
				return m, nil
			}
			it := items[p.sel]
			switch it.kind {
			case "file":
				for i, r := range rows {
					if r.kind == prFileRow && r.file == it.index {
						p.cur, p.list = i, false
						p.top = i
					}
				}
				return m, m.prNeed()
			case "commit":
				c := ""
				if it.index >= 0 {
					c = p.view.Commits[it.index].SHA
				}
				p.list = false
				if c == p.commit {
					return m, nil
				}
				p.commit, p.cur, p.top, p.loading = c, 0, 0, true
				return m, prFetch(a, p.session, p.number, c, false)
			case "check":
				if u := p.view.PR.Checks[it.index].URL; u != "" {
					return m, m.openLink(u)
				}
				p.note = "this check has no link"
			}
		}
		return m, nil
	}
	n := len(rows)
	switch k {
	case "up", "k":
		p.cur--
	case "down", "j":
		p.cur++
	case "pgup", "ctrl+u":
		p.cur -= h
	case "pgdown", "ctrl+d", "space":
		p.cur += h
	case "g", "home":
		p.cur = 0
	case "G", "end":
		p.cur = n - 1
	case "}", "{":
		step := map[string]int{"}": 1, "{": -1}[k]
		for i := p.cur + step; i >= 0 && i < n; i += step {
			if rows[i].kind == prFileRow {
				p.cur = i
				p.top = i
				break
			}
		}
	case "]", "[":
		step := map[string]int{"]": 1, "[": -1}[k]
		for i := p.cur + step; i >= 0 && i < n; i += step {
			if rows[i].kind == prHunkRow {
				p.cur = i
				break
			}
		}
	case "s":
		p.split = !p.split
		p.cur, p.top = m.prKeepFile(rows), 0
	case "/":
		p.finding, p.find = true, ""
		return m, nil
	case "n", "N":
		return m, m.prSearch(map[string]int{"n": 1, "N": -1}[k], false)
	case "o", "enter":
		return m.prOpenLine(rows)
	}
	p.cur = max(min(p.cur, n-1), 0)
	p.follow(h)
	return m, m.prNeed()
}

// prKeepFile is the row of the cursor's file header after the layout changes.
func (m chatView) prKeepFile(old []prRow) int {
	f := fileOf(old, m.prv.cur)
	for i, r := range m.prv.rows(m) {
		if r.kind == prFileRow && r.file == f {
			return i
		}
	}
	return 0
}

// prSearch moves the cursor to the next row holding the search, case-insensitive. Files not
// read yet are read first (the search runs again when they arrive), so it covers the whole PR.
func (m chatView) prSearch(step int, here bool) tea.Cmd {
	p := m.prv
	q := strings.ToLower(p.search)
	if q == "" || p.view == nil {
		return nil
	}
	if len(p.diffs) < len(p.view.Files) {
		a, ok := m.cfg.(prAPI)
		if !ok {
			return nil
		}
		p.pending, p.pendHere, p.note = step, here, "reading every file to search…"
		var cmds []tea.Cmd
		for pg := 0; pg*prDiffPage < len(p.view.Files); pg++ {
			if !p.asked[pg] {
				p.asked[pg] = true
				cmds = append(cmds, prPage(a, p.session, p.view, p.commit, p.key, pg))
			}
		}
		return tea.Batch(cmds...)
	}
	p.pending = 0
	rows := p.rows(m)
	start := p.cur + step
	if here {
		start = p.cur
	}
	for i := start; i >= 0 && i < len(rows); i += step {
		if strings.Contains(strings.ToLower(rows[i].text), q) {
			p.cur = i
			p.follow(m.prBodyH())
			p.note = ""
			return nil
		}
	}
	p.note = "no more matches for " + p.search
	return nil
}

// prOpenLine opens the cursor's file in /files at its line: the new line, else the old one's
// neighbour; esc there comes back here.
func (m chatView) prOpenLine(rows []prRow) (tea.Model, tea.Cmd) {
	p := m.prv
	f := fileOf(rows, p.cur)
	if f < 0 || p.view == nil || f >= len(p.view.Files) {
		return m, nil
	}
	line := 1
	if p.cur < len(rows) {
		r := rows[p.cur]
		switch {
		case r.new > 0:
			line = r.new
		case r.old > 0:
			line = r.old
		}
	}
	if p.view.Files[f].Status == "D" {
		p.note = "this file is deleted on the branch"
		return m, nil
	}
	return m.openFilesAt(p.view.Files[f].Path, line, overlayPR)
}

// prBox draws /pr over the screen: the branch and PR on top, the list on the left, the diff
// with its threads on the right.
func (m chatView) prBox(screen []string, w, h int) []string {
	t := m.th
	p := m.prv
	bw := m.prBoxW()
	tw := m.prListW()
	pw := m.prPaneW()
	body := m.prBodyH()
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	title := " PR"
	if d := p.fixed; d != nil {
		title = " Commit  " + t.Fg(t.Surface).Bold(true).Render(d.Short)
	} else if v := p.view; v != nil {
		title += "  " + t.Fg(t.Surface).Bold(true).Render(v.Branch)
		if v.Base != "" {
			title += t.Fg(t.Surface).Render(" → " + v.Base + fmt.Sprintf("  ↑%d ↓%d", v.Ahead, v.Behind))
		}
	}
	out := []string{fill(on(t.Accent), bw, spread(t.Fg(t.Surface).Bold(true).Render(title), t.Fg(t.Surface).Render("read-only  esc  "), bw))}
	if p.pick != nil {
		out = append(out, row(" "+t.Fg(t.Strong).Bold(true).Render("Pick a PR to review")+t.Fg(t.Muted).Render("  open first, then recently merged")))
		for _, l := range m.pickRows(bw, body) {
			out = append(out, row(l))
		}
		out = append(out, row(""), row("  "+keyHints(t, "j/k", "move", "enter", "review", "click", "review", "r", "reload", "esc", "back")))
	} else {
		out = append(out, row(" "+ansi.Truncate(m.prStatus(), bw-2, "…")))
		left := m.prList(tw, body)
		right := m.prPane(pw, body)
		sep := t.Fg(t.Border).Render("│")
		for i := range body {
			out = append(out, row(fill(on(t.Raised), tw, left[i])+sep+fill(on(t.Raised), pw, right[i])))
		}
		out = append(out, row(""), row("  "+m.prHint()))
	}
	p.gx, p.gy = boxOrigin(len(screen), len(out), bw, w)
	return m.overBox(screen, out, w)
}

// prStatus is the line under the title: the PR, its state, threads and checks, or why there
// is none; the commit the diff is filtered to.
func (m chatView) prStatus() string {
	t := m.th
	p := m.prv
	v := p.view
	switch {
	case p.err != "":
		return t.Fg(t.Err).Render("can't read the branch: " + p.err)
	case v == nil:
		return t.Fg(t.Muted).Render("reading…")
	case v.Notice != "":
		return t.Fg(t.Warn).Render(v.Notice)
	}
	var parts []string
	if d := p.fixed; d != nil {
		parts = append(parts, t.Fg(t.Text).Render(d.Author), t.Fg(t.Muted).Render(strings.Replace(d.Date, "T", " ", 1)))
		for _, r := range d.Refs {
			parts = append(parts, m.commitRef(r))
		}
		if d.PR > 0 {
			parts = append(parts, t.Fg(t.Info).Render(fmt.Sprintf("PR #%d", d.PR)))
		}
		if p.note != "" {
			parts = append(parts, t.Fg(t.Warn).Render(p.note))
		}
		return strings.Join(parts, t.Fg(t.Dim).Render(" · "))
	}
	if pr := v.PR; pr != nil {
		state := strings.ToLower(pr.State)
		c := t.Ok
		switch {
		case pr.Draft:
			state, c = "draft", t.Muted
		case pr.State == "MERGED":
			c = t.Info
		case pr.State == "CLOSED":
			c = t.Err
		}
		parts = append(parts, t.Fg(t.Strong).Bold(true).Render(fmt.Sprintf("#%d", pr.Number))+" "+t.Fg(t.Text).Render(pr.Title), t.Fg(c).Render(state))
		if pr.Review != "" {
			parts = append(parts, t.Fg(t.Muted).Render(strings.ToLower(strings.ReplaceAll(pr.Review, "_", " "))))
		}
		open := 0
		for _, th := range pr.Threads {
			if !th.Resolved {
				open++
			}
		}
		if len(pr.Threads) > 0 {
			c := t.Muted
			if open > 0 {
				c = t.Warn
			}
			parts = append(parts, t.Fg(c).Render(fmt.Sprintf("%d open thread%s", open, plural(open))))
		}
		var pass, fail, pend int
		for _, c := range pr.Checks {
			switch c.State {
			case "pass":
				pass++
			case "fail":
				fail++
			case "pending":
				pend++
			}
		}
		if len(pr.Checks) > 0 {
			parts = append(parts, t.Fg(t.Ok).Render(fmt.Sprintf("%d✓", pass))+" "+t.Fg(t.Err).Render(fmt.Sprintf("%d✗", fail))+" "+t.Fg(t.Warn).Render(fmt.Sprintf("%d…", pend)))
		}
	} else if v.GitHub == "" {
		parts = append(parts, t.Fg(t.Muted).Render("no PR for this branch yet"))
	}
	if v.GitHub != "" {
		parts = append(parts, t.Fg(t.Warn).Render(v.GitHub))
	}
	if p.commit != "" {
		for _, c := range v.Commits {
			if c.SHA == p.commit {
				parts = append(parts, t.Fg(t.Accent).Render("commit "+c.Short+" "+c.Subject))
			}
		}
	}
	if p.note != "" {
		parts = append(parts, t.Fg(t.Warn).Render(p.note))
	}
	return strings.Join(parts, t.Fg(t.Dim).Render(" · "))
}

func (m chatView) prHint() string {
	t := m.th
	p := m.prv
	switch {
	case p.finding:
		return t.Fg(t.Accent).Render("/") + t.Fg(t.Strong).Render(p.find) + t.Fg(t.Muted).Render("▏") + "   " + keyHints(t, "enter", "search", "esc", "cancel")
	case p.list:
		return keyHints(t, "j/k", "move", "enter", "go / filter / open check", "tab", "diff", "r", "refresh", "esc", "back")
	case p.fixed != nil:
		return keyHints(t, "j/k", "scroll", "{ }", "file", "[ ]", "hunk", "/ n", "search", "s", "split", "p", "pr", "o", "open file", "tab", "files", "esc", "back")
	}
	return keyHints(t, "j/k", "scroll", "{ }", "file", "[ ]", "hunk", "/ n", "search", "s", "split", "t", "resolved", "c", "commits", "o", "open file", "p", "PRs", "tab", "list", "esc", "close")
}

func (m chatView) prList(w, h int) []string {
	t := m.th
	p := m.prv
	out := make([]string, h)
	items := p.items()
	if len(items) == 0 {
		out[0] = " " + t.Fg(t.Muted).Render("reading…")
		return out
	}
	top := 0
	if p.list && p.sel >= h {
		top = p.sel - h + 1
	}
	cf := fileOf(p.rows(m), p.cur)
	for i := range h {
		j := top + i
		if j >= len(items) {
			break
		}
		it := items[j]
		var line string
		switch it.kind {
		case "head":
			line = " " + t.Fg(t.Strong).Bold(true).Render(it.text)
		case "file":
			f := p.view.Files[it.index]
			right := t.Fg(t.Ok).Render(fmt.Sprintf("+%d", f.Added)) + " " + t.Fg(t.Err).Render(fmt.Sprintf("−%d", f.Removed)) + " "
			c := t.Text
			if it.index == cf {
				c = t.Accent
			}
			line = spread("  "+t.Fg(m.markColor(f.Status)).Render(f.Status)+" "+t.Fg(c).Render(ansi.Truncate(f.Path, w-14, "…")), right, w)
		case "commit":
			c := t.Text
			if it.index >= 0 && p.view.Commits[it.index].SHA == p.commit || it.index < 0 && p.commit == "" {
				c = t.Accent
			}
			line = "  " + t.Fg(c).Render(ansi.Truncate(it.text, w-3, "…"))
		case "check":
			ck := p.view.PR.Checks[it.index]
			g, c := "…", t.Warn
			switch ck.State {
			case "pass":
				g, c = "✓", t.Ok
			case "fail":
				g, c = "✗", t.Err
			case "skip":
				g, c = "-", t.Muted
			}
			line = "  " + t.Fg(c).Render(g) + " " + t.Fg(t.Text).Render(ansi.Truncate(it.text, w-5, "…"))
		}
		if p.list && j == p.sel {
			line = fill(on(t.Focus), w, line)
		}
		out[i] = line
	}
	return out
}

func (m chatView) prPane(w, h int) []string {
	t := m.th
	p := m.prv
	out := make([]string, h)
	if p.view == nil {
		out[0] = "  " + t.Fg(t.Muted).Render("reading…")
		return out
	}
	rows := p.rows(m)
	if len(rows) == 0 {
		out[0] = "  " + t.Fg(t.Muted).Render("nothing changes against the base")
		return out
	}
	p.follow(h)
	const gut = 10
	for i := range h {
		j := p.top + i
		if j >= len(rows) {
			break
		}
		r := rows[j]
		var line string
		num := func(n int) string {
			if n <= 0 {
				return "    "
			}
			return fmt.Sprintf("%4d", n)
		}
		switch r.kind {
		case prFileRow:
			f := p.view.Files[r.file]
			right := t.Fg(t.Ok).Render(fmt.Sprintf("+%d", f.Added)) + " " + t.Fg(t.Err).Render(fmt.Sprintf("−%d", f.Removed)) + " "
			line = fill(on(t.Overlay), w, spread(" "+t.Fg(t.Strong).Bold(true).Render(ansi.Truncate(r.text, w-14, "…")), right, w))
		case prLineRow:
			line = t.Fg(t.Dim).Render(num(r.old)+" "+num(r.new)) + m.diffLine(r.text, w-gut+1)
		case prPairRow:
			line = m.splitLine(r.pair, w)
		case prHunkRow, prMetaRow:
			line = strings.Repeat(" ", gut-1) + m.diffLine(r.text, w-gut+1)
		case prThreadRow:
			bar, text := t.Muted, t.Muted
			if r.open {
				bar, text = t.Warn, t.Text
			}
			line = strings.Repeat(" ", gut) + t.Fg(bar).Render("┃ ") + t.Fg(text).Render(ansi.Truncate(r.text, w-gut-3, "…"))
		case prNoteRow:
			line = strings.Repeat(" ", gut) + t.Fg(t.Muted).Render(ansi.Truncate(r.text, w-gut-1, "…"))
		case prMsgRow:
			st := t.Fg(t.Text)
			if j == 0 {
				st = t.Fg(t.Strong).Bold(true)
			}
			line = "  " + st.Render(ansi.Truncate(r.text, w-3, "…"))
		}
		if j == p.cur && !p.list {
			line = t.Fg(t.Accent).Bold(true).Render("▌") + fill(on(t.Focus), w-1, ansi.Cut(line, 1, w))
		}
		out[i] = line
	}
	return out
}

// mention is a path:line a message names.
type mention struct {
	path string
	line int
}

var mentionRe = regexp.MustCompile("(?:^|[\\s(\\[`\"'])((?:[\\w.-]+/)*[\\w-][\\w.-]*\\.[A-Za-z]\\w*):(\\d+)")

// mentions is every path:line in s (a path with a file extension, then a line number).
func mentions(s string) []mention {
	var out []mention
	for _, mm := range mentionRe.FindAllStringSubmatch(s, -1) {
		n, err := strconv.Atoi(mm[2])
		if err == nil && n > 0 {
			out = append(out, mention{path: strings.TrimPrefix(mm[1], "./"), line: n})
		}
	}
	return out
}
