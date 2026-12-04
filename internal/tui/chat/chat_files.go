package chat

import (
	"context"
	"fmt"
	"image/color"
	"path"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/charmbracelet/x/ansi"
)

// filesAPI is what /files reads from the daemon; every call is a read.
type filesAPI interface {
	Files(ctx context.Context, session, p string) (api.FileList, error)
	File(ctx context.Context, session, p string, offset, limit int, hl bool) (api.FileWindow, error)
	FileMarks(ctx context.Context, session string) (api.FileMarks, error)
	FileDiff(ctx context.Context, session, p string) (api.FileDiff, error)
	FindFiles(ctx context.Context, session, q string) (api.FileFind, error)
}

const fileWindowLines = 400

// filesState is /files: a read-only explorer of the open session's folder. The tree loads one
// level per expanded folder; open files are tabs that hold one window of lines each.
type filesState struct {
	session  string
	kids     map[string][]api.FileEntry
	open     map[string]bool
	marks    map[string]string
	sel, top int
	tabs     []*fileTab
	tab      int
	inFile   bool // the file pane has the keys, else the tree
	jump     bool // ctrl+p: the file jump box
	query    string
	hits     []string
	hit      int
	err      string
	finding  bool // "/": typing a search for the open file or diff
	find     string
	grep     bool // ctrl+f: searching the whole folder
	gq, gran string
	ghits    []api.FileHit
	gsel     int
	ghidden  int
	gtrunc   bool
	gnote    string
}

// searchAPI is the whole-folder search /files offers on ctrl+f.
type searchAPI interface {
	SearchFiles(ctx context.Context, session, q string) (api.FileSearch, error)
}

type fileTab struct {
	path     string
	win      *api.FileWindow
	top      int
	loading  bool
	diff     []string
	showDiff bool
	split    bool // the diff side by side
	diffTop  int
	search   string
	md       bool     // a markdown file shown rendered (m toggles)
	mdLines  []string // the rendered lines, nil until drawn
	mdNote   string
	mdTop    int
	mdW      int
	mdBusy   bool
}

type fileRow struct {
	path  string
	name  string
	depth int
	dir   bool
}

type (
	filesListMsg struct {
		session, path string
		list          api.FileList
		err           error
	}
	filesMarksMsg struct {
		session string
		marks   map[string]string
	}
	fileWinMsg struct {
		session, path string
		win           api.FileWindow
		err           error
	}
	fileDiffMsg struct {
		session, path, diff string
	}
	filesFindMsg struct {
		session, q string
		paths      []string
	}
	filesSearchMsg struct {
		session, q string
		res        api.FileSearch
		err        error
	}
)

// openFilesArg is /files [path[:line]]: the explorer, at that file's line when one is named.
func (m chatView) openFilesArg(arg string) (tea.Model, tea.Cmd) {
	if arg == "" {
		return m.openFiles()
	}
	p, line := arg, 0
	if ms := mentions(" " + arg); len(ms) == 1 {
		p, line = ms[0].path, ms[0].line
	}
	return m.openFilesAt(p, line, overlayNone)
}

// openFilesAt opens /files on p at line (1-based; 0 is the top); esc there goes back to back.
// It is the jump target for a PR diff line and a path:line a message names.
func (m chatView) openFilesAt(p string, line int, back chatOverlay) (tea.Model, tea.Cmd) {
	n, cmd := m.openFiles()
	m = n.(chatView)
	a, ok := m.cfg.(filesAPI)
	if m.overlay != overlayFiles || !ok {
		return m, cmd
	}
	m.filesBack = back
	return m, tea.Batch(cmd, m.openFileAt(a, p, line))
}

// openFileAt opens p as a tab with line (1-based) at the top, reading the window around it.
func (m chatView) openFileAt(a filesAPI, p string, line int) tea.Cmd {
	fx := m.explorer
	cmd := m.openFileTab(a, p)
	t := fx.tabs[fx.tab]
	t.showDiff = false
	if line > 1 {
		t.md = false
	}
	if line <= 1 {
		return cmd
	}
	t.top = line - 1
	if w := t.win; w == nil || t.top < w.Offset || t.top >= w.Offset+len(w.Lines) {
		t.loading = true
		return fileWin(a, fx.session, p, max(t.top-fileWindowLines/4, 0))
	}
	return cmd
}

func searchFiles(a searchAPI, id, q string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := a.SearchFiles(ctx, id, q)
		return filesSearchMsg{session: id, q: q, res: r, err: err}
	}
}

// viewRoot is the id /files, /pr and /commits read through: the open session, else the folder
// the chat started in (api.Folder), so a chat with no session yet still sees its own project.
func (m chatView) viewRoot() string {
	if m.current != "" {
		return m.current
	}
	return api.Folder(m.dir)
}

// viewDir is the folder viewRoot reads, for titles.
func (m chatView) viewDir() string {
	if s, ok := m.session(); ok {
		return s.dir
	}
	if m.current != "" {
		return ""
	}
	return m.dir
}

func (m chatView) openFiles() (tea.Model, tea.Cmd) {
	id := m.viewRoot()
	a, ok := m.cfg.(filesAPI)
	if !ok {
		m.system("/files needs a daemon this chat can reach")
		return m, nil
	}
	if m.explorer == nil || m.explorer.session != id {
		m.explorer = &filesState{session: id, kids: map[string][]api.FileEntry{}, open: map[string]bool{"": true}, marks: map[string]string{}}
	}
	m.overlay = overlayFiles
	return m, tea.Batch(listFiles(a, id, ""), fileMarks(a, id))
}

func listFiles(a filesAPI, id, p string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := a.Files(ctx, id, p)
		return filesListMsg{session: id, path: p, list: l, err: err}
	}
}

func fileMarks(a filesAPI, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		mk, _ := a.FileMarks(ctx, id)
		return filesMarksMsg{session: id, marks: mk.Marks}
	}
}

func fileWin(a filesAPI, id, p string, offset int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		w, err := a.File(ctx, id, p, offset, fileWindowLines, true)
		return fileWinMsg{session: id, path: p, win: w, err: err}
	}
}

func fileDiff(a filesAPI, id, p string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		d, err := a.FileDiff(ctx, id, p)
		if err != nil {
			return fileDiffMsg{session: id, path: p, diff: "can't read the diff: " + err.Error()}
		}
		if d.Notice != "" {
			return fileDiffMsg{session: id, path: p, diff: d.Notice}
		}
		return fileDiffMsg{session: id, path: p, diff: d.Diff}
	}
}

func findFiles(a filesAPI, id, q string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		f, _ := a.FindFiles(ctx, id, q)
		return filesFindMsg{session: id, q: q, paths: f.Paths}
	}
}

// filesUpdate folds a daemon answer into /files; ok is false for other messages.
func (m chatView) filesUpdate(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	fx := m.explorer
	if fx == nil {
		return m, nil, false
	}
	switch msg := msg.(type) {
	case filesListMsg:
		if msg.session == fx.session {
			if msg.err != nil {
				fx.err = msg.err.Error()
			} else {
				fx.kids[msg.path] = msg.list.Entries
			}
		}
	case filesMarksMsg:
		if msg.session == fx.session && msg.marks != nil {
			fx.marks = msg.marks
		}
	case fileWinMsg:
		if t := fx.tabFor(msg.path); msg.session == fx.session && t != nil {
			t.loading = false
			if msg.err != nil {
				t.win = &api.FileWindow{Path: msg.path, Notice: "can't read this file: " + msg.err.Error()}
			} else {
				t.win = &msg.win
			}
		}
	case fileDiffMsg:
		if t := fx.tabFor(msg.path); msg.session == fx.session && t != nil {
			t.diff = strings.Split(strings.TrimRight(msg.diff, "\n"), "\n")
			if strings.TrimSpace(msg.diff) == "" {
				t.diff = []string{"no changes against HEAD"}
			}
		}
	case fileMDMsg:
		if t := fx.tabFor(msg.path); msg.session == fx.session && t != nil {
			t.mdBusy, t.mdLines, t.mdNote, t.mdW = false, msg.lines, msg.note, msg.width
			if msg.lines == nil {
				t.md = false
			}
		}
	case filesFindMsg:
		if msg.session == fx.session && msg.q == fx.query {
			fx.hits, fx.hit = msg.paths, 0
		}
	case filesSearchMsg:
		if msg.session == fx.session && msg.q == fx.gq {
			fx.gran, fx.ghits, fx.gsel, fx.ghidden, fx.gtrunc, fx.gnote = msg.q, msg.res.Hits, 0, msg.res.Hidden, msg.res.Truncated, msg.res.Notice
			if msg.err != nil {
				fx.err = "can't search: " + msg.err.Error()
			}
		}
	default:
		return m, nil, false
	}
	m.ver++
	return m, nil, true
}

func (fx *filesState) tabFor(p string) *fileTab {
	for _, t := range fx.tabs {
		if t.path == p {
			return t
		}
	}
	return nil
}

// rows is the tree as shown: each open folder's loaded children under it.
func (fx *filesState) rows() []fileRow {
	var out []fileRow
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range fx.kids[dir] {
			p := path.Join(dir, e.Name)
			out = append(out, fileRow{path: p, name: e.Name, depth: depth, dir: e.Dir})
			if e.Dir && fx.open[p] {
				walk(p, depth+1)
			}
		}
	}
	walk("", 0)
	return out
}

// mark is a file's change mark, or for a folder "•" when something under it changed.
func (fx *filesState) mark(r fileRow) string {
	if !r.dir {
		return fx.marks[r.path]
	}
	for p := range fx.marks {
		if strings.HasPrefix(p, r.path+"/") {
			return "•"
		}
	}
	return ""
}

func (m chatView) openFileTab(a filesAPI, p string) tea.Cmd {
	fx := m.explorer
	fx.inFile, fx.jump = true, false
	for i, t := range fx.tabs {
		if t.path == p {
			fx.tab = i
			return nil
		}
	}
	t := &fileTab{path: p, loading: true, md: isMD(p)}
	fx.tabs = append(fx.tabs, t)
	fx.tab = len(fx.tabs) - 1
	if t.md {
		return tea.Batch(fileWin(a, fx.session, p, 0), m.renderMD(a, t))
	}
	return fileWin(a, fx.session, p, 0)
}

func (m chatView) filesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	fx := m.explorer
	a, ok := m.cfg.(filesAPI)
	if fx == nil || !ok {
		m.overlay = overlayNone
		return m, nil
	}
	k := msg.String()
	m.ver++
	if fx.jump {
		switch k {
		case "esc":
			fx.jump = false
		case "enter":
			if fx.hit < len(fx.hits) {
				return m, m.openFileTab(a, fx.hits[fx.hit])
			}
		case "up", "ctrl+k":
			fx.hit = max(fx.hit-1, 0)
		case "down", "ctrl+j":
			fx.hit = min(fx.hit+1, max(len(fx.hits)-1, 0))
		case "backspace":
			if fx.query != "" {
				fx.query = fx.query[:len(fx.query)-1]
				return m, findFiles(a, fx.session, fx.query)
			}
		default:
			if t := msg.Text; t != "" && !strings.ContainsAny(t, "\n\r\t") {
				fx.query += t
				return m, findFiles(a, fx.session, fx.query)
			}
		}
		return m, nil
	}
	if fx.grep {
		switch k {
		case "esc":
			fx.grep = false
		case "enter":
			if fx.gran == fx.gq && fx.gsel < len(fx.ghits) {
				h := fx.ghits[fx.gsel]
				fx.grep = false
				return m, m.openFileAt(a, h.Path, h.Line)
			}
			if s, ok := m.cfg.(searchAPI); ok && strings.TrimSpace(fx.gq) != "" {
				return m, searchFiles(s, fx.session, fx.gq)
			}
		case "up", "ctrl+k":
			fx.gsel = max(fx.gsel-1, 0)
		case "down", "ctrl+j":
			fx.gsel = min(fx.gsel+1, max(len(fx.ghits)-1, 0))
		case "backspace":
			if fx.gq != "" {
				fx.gq = fx.gq[:len(fx.gq)-1]
			}
		default:
			if t := msg.Text; t != "" && !strings.ContainsAny(t, "\n\r\t") {
				fx.gq += t
			}
		}
		return m, nil
	}
	if fx.finding {
		switch k {
		case "esc":
			fx.finding = false
		case "enter":
			fx.finding = false
			if len(fx.tabs) > 0 {
				t := fx.tabs[fx.tab]
				t.search = fx.find
				m.searchNext(t, 1, true)
			}
		case "backspace":
			if fx.find != "" {
				fx.find = fx.find[:len(fx.find)-1]
			}
		default:
			if t := msg.Text; t != "" && !strings.ContainsAny(t, "\n\r\t") {
				fx.find += t
			}
		}
		return m, nil
	}
	switch k {
	case "esc", "q":
		m.overlay, m.filesBack = m.filesBack, overlayNone
		return m, nil
	case "ctrl+f":
		if _, ok := m.cfg.(searchAPI); ok {
			fx.grep, fx.jump = true, false
		}
		return m, nil
	case "ctrl+p":
		fx.jump, fx.query, fx.hits, fx.hit = true, "", nil, 0
		return m, findFiles(a, fx.session, "")
	case "tab":
		fx.inFile = !fx.inFile && len(fx.tabs) > 0
		return m, nil
	case "}":
		if len(fx.tabs) > 0 {
			fx.tab = (fx.tab + 1) % len(fx.tabs)
		}
		return m, nil
	case "{":
		if len(fx.tabs) > 0 {
			fx.tab = (fx.tab + len(fx.tabs) - 1) % len(fx.tabs)
		}
		return m, nil
	case "x":
		if len(fx.tabs) > 0 {
			fx.tabs = append(fx.tabs[:fx.tab], fx.tabs[fx.tab+1:]...)
			fx.tab = min(fx.tab, max(len(fx.tabs)-1, 0))
			fx.inFile = fx.inFile && len(fx.tabs) > 0
		}
		return m, nil
	case "r":
		fx.kids = map[string][]api.FileEntry{}
		cmds := []tea.Cmd{fileMarks(a, fx.session)}
		for p := range fx.open {
			if fx.open[p] {
				cmds = append(cmds, listFiles(a, fx.session, p))
			}
		}
		return m, tea.Batch(cmds...)
	}
	if fx.inFile && len(fx.tabs) > 0 {
		if k == "/" {
			fx.finding, fx.find = true, ""
			return m, nil
		}
		return m, m.fileTabKey(a, fx.tabs[fx.tab], k)
	}
	rows := fx.rows()
	switch k {
	case "up", "k":
		fx.sel = max(fx.sel-1, 0)
	case "down", "j":
		fx.sel = min(fx.sel+1, max(len(rows)-1, 0))
	case "pgup":
		fx.sel = max(fx.sel-10, 0)
	case "pgdown":
		fx.sel = min(fx.sel+10, max(len(rows)-1, 0))
	case "left", "h":
		if fx.sel < len(rows) {
			r := rows[fx.sel]
			if r.dir && fx.open[r.path] {
				fx.open[r.path] = false
			} else if parent := path.Dir(r.path); parent != "." {
				for i, x := range rows {
					if x.path == parent {
						fx.sel = i
						fx.open[parent] = false
					}
				}
			}
		}
	case "enter", "right", "l", "d":
		if fx.sel >= len(rows) {
			return m, nil
		}
		r := rows[fx.sel]
		if r.dir {
			fx.open[r.path] = !fx.open[r.path] || k == "right" || k == "l"
			if _, loaded := fx.kids[r.path]; fx.open[r.path] && !loaded {
				return m, listFiles(a, fx.session, r.path)
			}
			return m, nil
		}
		cmd := m.openFileTab(a, r.path)
		if k == "d" {
			t := fx.tabs[fx.tab]
			t.showDiff = true
			return m, tea.Batch(cmd, fileDiff(a, fx.session, r.path))
		}
		return m, cmd
	}
	return m, nil
}

func (m chatView) fileTabKey(a filesAPI, t *fileTab, k string) tea.Cmd {
	rows := max(m.height-8, 1)
	if t.showDiff {
		switch k {
		case "d":
			t.showDiff = false
		case "up", "k":
			t.diffTop = max(t.diffTop-1, 0)
		case "down", "j":
			t.diffTop = min(t.diffTop+1, max(len(t.diff)-1, 0))
		case "pgup":
			t.diffTop = max(t.diffTop-rows, 0)
		case "pgdown", "space":
			t.diffTop = min(t.diffTop+rows, max(len(t.diff)-1, 0))
		case "s":
			t.split = !t.split
		case "]", "[":
			step := map[string]int{"]": 1, "[": -1}[k]
			for i := t.diffTop + step; i >= 0 && i < len(t.diff); i += step {
				if strings.HasPrefix(t.diff[i], "@@") {
					t.diffTop = i
					break
				}
			}
		case "n", "N":
			m.searchNext(t, map[string]int{"n": 1, "N": -1}[k], false)
		}
		return nil
	}
	if k == "m" {
		return m.toggleMD(a, t)
	}
	if t.mdShown() {
		n := len(t.mdLines)
		switch k {
		case "up", "k":
			t.mdTop--
		case "down", "j":
			t.mdTop++
		case "pgup":
			t.mdTop -= rows
		case "pgdown", "space":
			t.mdTop += rows
		case "g", "home":
			t.mdTop = 0
		case "G", "end":
			t.mdTop = n
		case "left", "h":
			m.explorer.inFile = false
		case "d":
			t.showDiff = true
			if t.diff == nil {
				return fileDiff(a, m.explorer.session, t.path)
			}
		}
		t.mdTop = max(min(t.mdTop, n-rows), 0)
		return nil
	}
	total := 0
	if t.win != nil {
		total = t.win.Total
	}
	switch k {
	case "d":
		t.showDiff = true
		if t.diff == nil {
			return fileDiff(a, m.explorer.session, t.path)
		}
		return nil
	case "up", "k":
		t.top--
	case "down", "j":
		t.top++
	case "pgup":
		t.top -= rows
	case "pgdown", "space":
		t.top += rows
	case "g", "home":
		t.top = 0
	case "G", "end":
		t.top = total - rows
	case "left", "h":
		m.explorer.inFile = false
		return nil
	case "n", "N":
		m.searchNext(t, map[string]int{"n": 1, "N": -1}[k], false)
	}
	t.top = max(min(t.top, total-rows), 0)
	if w := t.win; w != nil && !t.loading && total > 0 && (t.top < w.Offset || t.top+rows > w.Offset+len(w.Lines) && w.Offset+len(w.Lines) < total) {
		t.loading = true
		return fileWin(a, m.explorer.session, t.path, max(t.top-fileWindowLines/4, 0))
	}
	return nil
}

// searchNext moves the open file (its loaded window) or diff to the next line holding the
// search, case-insensitive; from the current line itself when here is set.
func (m chatView) searchNext(t *fileTab, step int, here bool) {
	q := strings.ToLower(t.search)
	if q == "" {
		return
	}
	lines, top, base := t.diff, t.diffTop, 0
	if !t.showDiff {
		if t.win == nil {
			return
		}
		lines, top, base = t.win.Lines, t.top-t.win.Offset, t.win.Offset
	}
	start := top + step
	if here {
		start = top
	}
	for i := start; i >= 0 && i < len(lines); i += step {
		if strings.Contains(strings.ToLower(lines[i]), q) {
			if t.showDiff {
				t.diffTop = i
			} else {
				t.top = base + i
			}
			return
		}
	}
	m.explorer.err = "no more matches for " + t.search
}

// splitDiff pairs a unified diff's removed and added runs side by side: each row is the old
// line and the new line ("" where a side has none); context lines sit on both sides.
func splitDiff(lines []string) [][2]string {
	var out [][2]string
	var del, add []string
	flush := func() {
		for i := range max(len(del), len(add)) {
			var r [2]string
			if i < len(del) {
				r[0] = del[i]
			}
			if i < len(add) {
				r[1] = add[i]
			}
			out = append(out, r)
		}
		del, add = nil, nil
	}
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "---"), strings.HasPrefix(l, "+++"):
			flush()
			out = append(out, [2]string{l, l})
		case strings.HasPrefix(l, "-"):
			del = append(del, l)
		case strings.HasPrefix(l, "+"):
			add = append(add, l)
		default:
			flush()
			out = append(out, [2]string{l, l})
		}
	}
	flush()
	return out
}

// diffColor is the theme color of a unified diff line: headers muted, hunks info, added ok,
// removed err. side keeps a split row's other side plain: -1 is the old side, 1 the new, 0 both.
func (m chatView) diffColor(l string, side int) color.Color {
	t := m.th
	switch {
	case strings.HasPrefix(l, "+++"), strings.HasPrefix(l, "---"), strings.HasPrefix(l, "diff "), strings.HasPrefix(l, "index "):
		return t.Muted
	case strings.HasPrefix(l, "@@"):
		return t.Info
	case side >= 0 && strings.HasPrefix(l, "+"):
		return t.Ok
	case side <= 0 && strings.HasPrefix(l, "-"):
		return t.Err
	}
	return t.Text
}

// diffLine draws one unified diff line w cells wide.
func (m chatView) diffLine(l string, w int) string {
	return " " + m.th.Fg(m.diffColor(l, 0)).Render(ansi.Truncate(strings.ReplaceAll(l, "\t", "    "), w-1, "…"))
}

// splitLine draws a split diff row: the old line and the new line side by side, w cells wide.
func (m chatView) splitLine(r [2]string, w int) string {
	t := m.th
	half := (w - 3) / 2
	side := func(l string, s int) string {
		return fill(on(t.Raised), half, " "+t.Fg(m.diffColor(l, s)).Render(ansi.Truncate(strings.ReplaceAll(l, "\t", "    "), half-1, "…")))
	}
	return side(r[0], -1) + t.Fg(t.Border).Render("│") + side(r[1], 1)
}

// hlColor is the theme color of a highlight class from smithy-md.
func (m chatView) hlColor(class string) color.Color {
	t := m.th
	switch class {
	case "k":
		return t.Accent
	case "s":
		return t.Ok
	case "c":
		return t.Muted
	case "n":
		return t.Warn
	case "f":
		return t.Info
	case "t":
		return t.Strong
	}
	return t.Text
}

func (m chatView) markColor(mark string) color.Color {
	switch mark {
	case "A", "U":
		return m.th.Ok
	case "D":
		return m.th.Err
	case "R":
		return m.th.Info
	}
	return m.th.Warn
}

// filesBox draws /files over the screen: the tree on the left, the open file's tabs and lines
// (or its diff, or the ctrl+p jump box) on the right.
func (m chatView) filesBox(screen []string, w, h int) []string {
	t := m.th
	fx := m.explorer
	bw := max(w-4, 40)
	bh := max(h-4, 8)
	tw := min(max(bw/3, 18), 40)
	pw := bw - tw - 1
	body := bh - 3
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	title := " Files"
	if d := m.viewDir(); d != "" {
		title += "  " + t.Fg(t.Surface).Render(d)
	}
	out := []string{fill(on(t.Accent), bw, spread(t.Fg(t.Surface).Bold(true).Render(title), t.Fg(t.Surface).Render("read-only  esc  "), bw))}
	left := m.filesTree(fx, tw, body)
	right := m.filesPane(fx, pw, body)
	sep := t.Fg(t.Border).Render("│")
	for i := range body {
		out = append(out, row(fill(on(t.Raised), tw, left[i])+sep+fill(on(t.Raised), pw, right[i])))
	}
	out = append(out, row(""), row("  "+m.filesHint(fx)))
	return m.overBox(screen, out, w)
}

// filesHint is the key footer for what /files shows now: the tree, a file, a diff, the jump
// box or a search being typed.
func (m chatView) filesHint(fx *filesState) string {
	t := m.th
	switch {
	case fx.grep:
		return keyHints(t, "type", "text", "enter", "search / open", "↑↓", "pick", "esc", "back")
	case fx.jump:
		return keyHints(t, "type", "filter", "↑↓", "pick", "enter", "open", "esc", "back")
	case fx.finding:
		return t.Fg(t.Accent).Render("/") + t.Fg(t.Strong).Render(fx.find) + t.Fg(t.Muted).Render("▏") + "   " + keyHints(t, "enter", "search", "esc", "cancel")
	case fx.inFile && len(fx.tabs) > 0 && fx.tabs[fx.tab].showDiff:
		return keyHints(t, "j/k", "scroll", "[ ]", "hunk", "s", "split", "/ n", "search", "d", "file", "{ }", "tabs", "tab", "tree", "esc", "close")
	case fx.inFile && len(fx.tabs) > 0 && isMD(fx.tabs[fx.tab].path):
		return keyHints(t, "j/k", "scroll", "m", map[bool]string{true: "source", false: "rendered"}[fx.tabs[fx.tab].md], "/ n", "search", "d", "diff", "{ }", "tabs", "x", "close tab", "tab", "tree", "esc", "close")
	case fx.inFile && len(fx.tabs) > 0:
		return keyHints(t, "j/k", "scroll", "g/G", "top/end", "/ n", "search", "d", "diff", "{ }", "tabs", "x", "close tab", "tab", "tree", "esc", "close")
	}
	return keyHints(t, "j/k", "move", "enter", "open", "d", "diff", "tab", "file", "{ }", "tabs", "ctrl+p", "jump", "ctrl+f", "search", "r", "reload", "esc", "close")
}

func (m chatView) filesTree(fx *filesState, w, h int) []string {
	t := m.th
	rows := fx.rows()
	if fx.sel < fx.top {
		fx.top = fx.sel
	}
	if fx.sel >= fx.top+h {
		fx.top = fx.sel - h + 1
	}
	out := make([]string, h)
	if len(rows) == 0 {
		msg := "reading…"
		if fx.err != "" {
			msg = fx.err
		} else if l, ok := fx.kids[""]; ok && len(l) == 0 {
			msg = "empty folder"
		}
		out[0] = " " + t.Fg(t.Muted).Render(msg)
		return out
	}
	for i := range h {
		j := fx.top + i
		if j >= len(rows) {
			break
		}
		r := rows[j]
		icon := "  "
		if r.dir {
			icon = map[bool]string{true: "▾ ", false: "▸ "}[fx.open[r.path]]
		}
		name := ansi.Truncate(strings.Repeat("  ", r.depth)+icon+r.name, w-4, "…")
		c := t.Text
		if r.dir {
			c = t.Strong
		}
		mk := fx.mark(r)
		right := ""
		if mk != "" {
			right = t.Fg(m.markColor(mk)).Bold(true).Render(mk) + " "
		}
		line := spread(" "+t.Fg(c).Render(name), right, w)
		if j == fx.sel {
			bg := t.Overlay
			if !fx.inFile {
				bg = t.Focus
			}
			line = fill(on(bg), w, line)
		}
		out[i] = line
	}
	return out
}

func (m chatView) filesPane(fx *filesState, w, h int) []string {
	t := m.th
	out := make([]string, h)
	if fx.grep {
		return m.grepPane(fx, w, h)
	}
	if fx.jump {
		out[0] = " " + t.Fg(t.Accent).Render("›") + " " + t.Fg(t.Strong).Render(fx.query) + t.Fg(t.Muted).Render("▏")
		for i, p := range fx.hits {
			if i+2 >= h {
				break
			}
			l := "   " + ansi.Truncate(p, w-4, "…")
			if i == fx.hit {
				l = fill(on(t.Focus), w, " "+t.Fg(t.Accent).Render("›")+" "+t.Fg(t.Strong).Render(ansi.Truncate(p, w-4, "…")))
			}
			out[i+2] = l
		}
		if len(fx.hits) == 0 {
			out[2] = "   " + t.Fg(t.Muted).Render("no matching files")
		}
		return out
	}
	if len(fx.tabs) == 0 {
		out[1] = "  " + t.Fg(t.Muted).Render("pick a file on the left, or ctrl+p to jump to one")
		return out
	}
	var tabs []string
	for i, tb := range fx.tabs {
		name := path.Base(tb.path)
		if mk := fx.marks[tb.path]; mk != "" {
			name += " " + t.Fg(m.markColor(mk)).Render(mk)
		}
		if i == fx.tab {
			tabs = append(tabs, t.Fg(t.Strong).Bold(true).Underline(true).Render(" "+name+" "))
		} else {
			tabs = append(tabs, t.Fg(t.Muted).Render(" "+name+" "))
		}
	}
	tb := fx.tabs[fx.tab]
	toggle := ""
	if isMD(tb.path) && !tb.showDiff {
		mode := func(s string, on bool) string {
			if on {
				return m.chip(" "+s+" ", t.Surface, t.Accent, true)
			}
			return m.chip(" "+s+" ", t.Muted, t.Overlay, false)
		}
		toggle = mode("rendered", tb.md) + mode("source", !tb.md) + " "
	}
	out[0] = spread(ansi.Truncate(strings.Join(tabs, t.Fg(t.Border).Render("│")), w-ansi.StringWidth(toggle)-1, "…"), toggle, w)
	body := out[1:]
	if tb.mdShown() {
		for i := range body {
			j := tb.mdTop + i
			if j >= len(tb.mdLines) {
				break
			}
			body[i] = " " + ansi.Truncate(tb.mdLines[j], w-1, "")
		}
		if tb.mdNote != "" && len(body) > 0 {
			body[len(body)-1] = "  " + t.Fg(t.Muted).Render(ansi.Truncate(tb.mdNote, w-3, "…"))
		}
		return out
	}
	if tb.showDiff {
		if tb.diff == nil {
			body[0] = "  " + t.Fg(t.Muted).Render("reading the diff…")
			return out
		}
		if tb.split {
			rows := splitDiff(tb.diff[tb.diffTop:])
			for i := range body {
				if i >= len(rows) {
					break
				}
				body[i] = m.splitLine(rows[i], w)
			}
			return out
		}
		for i := range body {
			j := tb.diffTop + i
			if j >= len(tb.diff) {
				break
			}
			body[i] = m.diffLine(tb.diff[j], w)
		}
		return out
	}
	win := tb.win
	if win == nil {
		body[0] = "  " + t.Fg(t.Muted).Render("reading…")
		return out
	}
	if win.Notice != "" {
		body[0] = "  " + t.Fg(t.Warn).Render(win.Notice)
		return out
	}
	gw := len(strconv.Itoa(max(win.Total, 1)))
	for i := range body {
		n := tb.top + i
		if n >= win.Total {
			break
		}
		k := n - win.Offset
		num := t.Fg(t.Dim).Render(fmt.Sprintf(" %*d ", gw, n+1))
		if k < 0 || k >= len(win.Lines) {
			body[i] = num
			continue
		}
		var b strings.Builder
		if k < len(win.Spans) {
			for _, sp := range win.Spans[k] {
				b.WriteString(t.Fg(m.hlColor(sp[0])).Render(strings.ReplaceAll(sp[1], "\t", "    ")))
			}
		} else {
			b.WriteString(t.Fg(t.Text).Render(strings.ReplaceAll(win.Lines[k], "\t", "    ")))
		}
		body[i] = num + ansi.Truncate(b.String(), w-gw-3, "…")
	}
	return out
}

// grepPane is ctrl+f in /files: the search box and the matching lines, path:line first.
func (m chatView) grepPane(fx *filesState, w, h int) []string {
	t := m.th
	out := make([]string, h)
	out[0] = " " + t.Fg(t.Accent).Render("⌕") + " " + t.Fg(t.Strong).Render(fx.gq) + t.Fg(t.Muted).Render("▏")
	if fx.gran == "" || fx.gran != fx.gq {
		out[2] = "   " + t.Fg(t.Muted).Render("enter searches every file of the folder (sensitive files are left out)")
		return out
	}
	foot := ""
	switch {
	case fx.gtrunc:
		foot = "only the first " + strconv.Itoa(len(fx.ghits)) + " matches"
	case len(fx.ghits) > 0:
		foot = strconv.Itoa(len(fx.ghits)) + " match" + map[bool]string{true: "es"}[len(fx.ghits) != 1]
	}
	if fx.ghidden > 0 {
		foot = strings.TrimPrefix(foot+" · ", " · ") + strconv.Itoa(fx.ghidden) + " sensitive file" + plural(fx.ghidden) + " hidden"
	}
	if fx.gnote != "" {
		foot = strings.TrimPrefix(foot+" · ", " · ") + fx.gnote
	}
	if foot != "" {
		out[1] = "   " + t.Fg(t.Muted).Render(foot)
	}
	if len(fx.ghits) == 0 {
		out[2] = "   " + t.Fg(t.Muted).Render("no matching lines")
		return out
	}
	room := h - 2
	top := 0
	if fx.gsel >= room {
		top = fx.gsel - room + 1
	}
	for i := range room {
		j := top + i
		if j >= len(fx.ghits) {
			break
		}
		hit := fx.ghits[j]
		where := hit.Path + ":" + strconv.Itoa(hit.Line)
		l := t.Fg(t.Info).Render(where) + "  " + t.Fg(t.Text).Render(strings.TrimSpace(strings.ReplaceAll(hit.Text, "\t", " ")))
		l = ansi.Truncate(l, w-4, "…")
		if j == fx.gsel {
			out[i+2] = fill(on(t.Focus), w, " "+t.Fg(t.Accent).Render("›")+" "+l)
		} else {
			out[i+2] = "   " + l
		}
	}
	return out
}
