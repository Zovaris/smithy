package chat

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

var _ storageAPI = (*api.Client)(nil)

// storageAPI is what /storage reads and frees through the daemon.
type storageAPI interface {
	Storage(ctx context.Context, days int) (api.StorageReport, error)
	StorageClean(ctx context.Context, action string, days int) (api.StorageFreed, error)
	StorageWorktrees(ctx context.Context) (api.StorageWorktrees, error)
	RemoveWorktree(ctx context.Context, r api.StorageRemove) (api.StorageFreed, error)
}

// cleanHint is what enter does on a part's row.
var cleanHint = map[string]string{"sessions": "enter deletes old", "vacuum": "enter vacuums", "logs": "enter clears", "caches": "enter clears"}

// storageDays are the ages t cycles through for deleting archived sessions.
var storageDays = []int{7, 30, 90, 365}

// storagePanel is /storage: the smithy home by kind with its clean actions, and each project's
// worktrees. A delete asks once (ask), a dirty worktree a second time (dirty).
type storagePanel struct {
	sel   int
	days  int
	rep   *api.StorageReport
	wts   *api.StorageWorktrees
	err   string
	ask   string
	dirty bool
	busy  bool
}

type storageMsg struct {
	rep *api.StorageReport
	wts *api.StorageWorktrees
	err error
}

type storageDoneMsg struct {
	f     api.StorageFreed
	what  string
	err   error
	dirty string // a worktree the daemon refused as dirty: ask the second question
}

// storageRow is one selectable line: a clean action, a repo (delete all merged) or a worktree.
type storageRow struct {
	part *api.StoragePart
	repo *api.StorageRepo
	wt   *api.StorageWorktree
}

func (m chatView) loadStorage() tea.Cmd {
	sa, _ := m.sess.(storageAPI)
	if sa == nil {
		return nil
	}
	days := m.storage.days
	// The usage shows at once; the worktrees (git and gh per worktree) follow when they are read.
	return tea.Batch(func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := sa.Storage(ctx, days)
		if err != nil {
			return storageMsg{err: err}
		}
		return storageMsg{rep: &r}
	}, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		w, err := sa.StorageWorktrees(ctx)
		if err != nil {
			return storageMsg{err: err}
		}
		return storageMsg{wts: &w}
	})
}

func (m chatView) openStorage() (chatView, tea.Cmd) {
	if _, ok := m.sess.(storageAPI); !ok {
		m.system("storage needs the daemon")
		return m, nil
	}
	if m.storage.days == 0 {
		m.storage.days = 30
	}
	m.storage.sel, m.storage.ask, m.storage.dirty = 0, "", false
	m.overlay = overlayStorage
	return m, m.loadStorage()
}

func (m chatView) storageLoaded(msg storageMsg) chatView {
	m.storage.err = ""
	if msg.err != nil {
		m.storage.err = msg.err.Error()
	}
	if msg.rep != nil {
		m.storage.rep = msg.rep
	}
	if msg.wts != nil {
		m.storage.wts = msg.wts
	}
	m.storage.sel = min(m.storage.sel, max(len(m.storageRows())-1, 0))
	return m
}

// storageRows are the lines a key acts on, in the order the box lists them.
func (m chatView) storageRows() []storageRow {
	var out []storageRow
	if r := m.storage.rep; r != nil {
		for i := range r.Parts {
			if r.Parts[i].Clean != "" {
				out = append(out, storageRow{part: &r.Parts[i]})
			}
		}
	}
	if w := m.storage.wts; w != nil {
		for i := range w.Repos {
			rp := &w.Repos[i]
			out = append(out, storageRow{repo: rp})
			for j := range rp.Worktrees {
				out = append(out, storageRow{repo: rp, wt: &rp.Worktrees[j]})
			}
		}
	}
	return out
}

func mergedClean(r *api.StorageRepo) (int, int64) {
	n, b := 0, int64(0)
	for _, w := range r.Worktrees {
		if w.Merged && !w.Dirty && !w.Locked && !w.Busy && !w.Here {
			n++
			b += w.Bytes
		}
	}
	return n, b
}

func wtName(w *api.StorageWorktree) string {
	if w.Branch != "" {
		return w.Branch
	}
	return filepath.Base(w.Path)
}

func rowKey(r storageRow) string {
	switch {
	case r.part != nil:
		return "part:" + r.part.Key
	case r.wt != nil:
		return "wt:" + r.wt.Path
	}
	return "merged:" + r.repo.Repo
}

// question is what a row asks before it deletes; "" when it has nothing to do.
func (m chatView) question(r storageRow) string {
	rep := m.storage.rep
	switch {
	case r.part != nil:
		switch r.part.Clean {
		case "sessions":
			if rep == nil || rep.Prunable == 0 {
				return ""
			}
			return fmt.Sprintf("Delete %s older than %d days?", text.Plural(rep.Prunable, "archived session", "archived sessions"), rep.Days)
		case "vacuum":
			return "Compact smithy.db now?"
		case "logs":
			return "Empty " + text.Plural(r.part.Count, "log file", "log files") + " (" + text.Bytes(r.part.Bytes) + ")?"
		case "caches":
			return "Clear the caches (" + text.Bytes(r.part.Bytes) + ")?"
		}
	case r.wt != nil:
		w := r.wt
		if w.Locked || w.Busy || w.Here {
			return ""
		}
		if w.Dirty {
			return "Delete " + wtName(w) + "? It has uncommitted changes."
		}
		return "Delete worktree " + wtName(w) + " (" + text.Bytes(w.Bytes) + ")? The branch stays."
	case r.repo != nil:
		if n, b := mergedClean(r.repo); n > 0 {
			return fmt.Sprintf("Delete %s of %s (%s)?", text.Plural(n, "merged worktree", "merged worktrees"), r.repo.Name, text.Bytes(b))
		}
	}
	return ""
}

// storageRun runs the confirmed delete of r (force: the dirty worktree's second yes).
func (m chatView) storageRun(r storageRow, force bool) tea.Cmd {
	sa, _ := m.sess.(storageAPI)
	if sa == nil {
		return nil
	}
	days := m.storage.days
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		switch {
		case r.part != nil:
			f, err := sa.StorageClean(ctx, r.part.Clean, days)
			return storageDoneMsg{f: f, what: strings.ToLower(r.part.Label), err: err}
		case r.wt != nil:
			f, err := sa.RemoveWorktree(ctx, api.StorageRemove{Repo: r.repo.Repo, Path: r.wt.Path, Force: force})
			if err != nil && strings.Contains(err.Error(), "uncommitted") {
				return storageDoneMsg{dirty: r.wt.Path}
			}
			return storageDoneMsg{f: f, what: "worktree " + wtName(r.wt), err: err}
		}
		f, err := sa.RemoveWorktree(ctx, api.StorageRemove{Repo: r.repo.Repo, Merged: true})
		return storageDoneMsg{f: f, what: "merged worktrees of " + r.repo.Name, err: err}
	}
}

func (m chatView) storageDone(msg storageDoneMsg) (chatView, tea.Cmd) {
	m.storage.busy = false
	if msg.dirty != "" {
		m.storage.ask, m.storage.dirty = "wt:"+msg.dirty, true
		return m, m.loadStorage()
	}
	m.storage.ask, m.storage.dirty = "", false
	switch {
	case msg.err != nil:
		m.status("could not delete: " + kit.Clean(msg.err.Error()))
	case msg.f.Removed == 0 && msg.f.Freed == 0:
		m.status("nothing to free: " + msg.what)
	default:
		line := "freed " + text.Bytes(msg.f.Freed) + ": " + msg.what
		if len(msg.f.Kept) > 0 {
			line += " · kept " + strings.Join(msg.f.Kept, ", ")
		}
		m.status(line)
	}
	return m, m.loadStorage()
}

func (m chatView) storageKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	rows := m.storageRows()
	n := len(rows)
	if m.storage.ask != "" {
		switch msg.String() {
		case "y", "Y":
			if m.storage.busy || m.storage.sel >= n {
				return m, nil
			}
			r := rows[m.storage.sel]
			if r.wt != nil && r.wt.Dirty && !m.storage.dirty {
				m.storage.dirty = true
				return m, nil
			}
			m.storage.busy = true
			return m, m.storageRun(r, m.storage.dirty)
		case "n", "N", "esc", "q":
			m.storage.ask, m.storage.dirty = "", false
		}
		return m, nil
	}
	switch msg.String() {
	case "esc", "q":
		m.overlay = overlayNone
	case "up":
		m.storage.sel = wrapStep(m.storage.sel, -1, max(n, 1))
	case "down":
		m.storage.sel = wrapStep(m.storage.sel, 1, max(n, 1))
	case "r":
		return m, m.loadStorage()
	case "t":
		i := 0
		for j, d := range storageDays {
			if d == m.storage.days {
				i = j
			}
		}
		m.storage.days = storageDays[(i+1)%len(storageDays)]
		return m, m.loadStorage()
	case "enter", "d", "delete", "backspace":
		if m.storage.sel < n && m.question(rows[m.storage.sel]) != "" {
			m.storage.ask = rowKey(rows[m.storage.sel])
		}
	}
	return m, nil
}

func (m chatView) storageBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	var items []boxItem
	if r := m.storage.rep; r != nil {
		items = append(items, boxItem{group: "Usage"})
		for _, p := range r.Parts {
			hint := ""
			switch {
			case p.Within != "":
				hint = "inside " + p.Within
			case p.Key == "sessions_archived":
				hint = fmt.Sprintf("%d · %d older than %d days", p.Count, r.Prunable, r.Days)
			case p.Count > 0:
				hint = fmt.Sprint(p.Count)
			}
			if act := cleanHint[p.Clean]; act != "" {
				if hint != "" {
					hint += " · "
				}
				hint += act
			}
			items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: p.Label, hint: hint, key: text.Bytes(p.Bytes), static: p.Clean == ""})
		}
	}
	if m.storage.wts == nil && m.storage.rep != nil {
		items = append(items, boxItem{group: "Worktrees"}, boxItem{label: "Listing the worktrees…", static: true})
	}
	if wt := m.storage.wts; wt != nil {
		auto := "auto-remove off"
		if wt.Auto {
			auto = "auto-remove on"
		}
		items = append(items, boxItem{group: "Worktrees · " + auto})
		for i := range wt.Repos {
			rp := &wt.Repos[i]
			nm, _ := mergedClean(rp)
			hint := text.Plural(len(rp.Worktrees), "worktree", "worktrees")
			if nm > 0 {
				hint += " · enter deletes " + fmt.Sprint(nm) + " merged"
			}
			if rp.Error != "" {
				hint = kit.Clean(rp.Error)
			}
			var size int64
			for _, x := range rp.Worktrees {
				size += x.Bytes
			}
			items = append(items, boxItem{glyph: "▸", color: t.Accent, label: rp.Name, hint: hint, key: text.Bytes(size)})
			for j := range rp.Worktrees {
				x := &rp.Worktrees[j]
				var tags []string
				if x.Kind != "other" {
					tags = append(tags, x.Kind)
				}
				if x.PR != nil {
					tags = append(tags, fmt.Sprintf("#%d %s", x.PR.Number, strings.ToLower(x.PR.State)))
				} else if x.Merged {
					tags = append(tags, "merged")
				}
				g, c := t.G.Dot, t.Muted
				if x.Merged {
					g, c = t.G.Pass, t.Ok
				}
				if x.Dirty {
					tags = append(tags, "uncommitted")
					c = t.Warn
				}
				for _, s := range []struct {
					on   bool
					word string
				}{{x.Locked, "locked"}, {x.Busy, "a session works here"}, {x.Here, "smithy runs here"}} {
					if s.on {
						tags = append(tags, s.word)
					}
				}
				items = append(items, boxItem{glyph: g, color: c, label: "  " + kit.Clean(wtName(x)), hint: strings.Join(tags, " · "), key: text.Bytes(x.Bytes)})
			}
		}
		if len(wt.Repos) == 0 {
			items = append(items, boxItem{label: "No git projects yet: the worktrees of the projects smithy knows show here.", static: true})
		}
	}
	if len(items) == 0 {
		label := "Measuring…"
		if m.storage.err != "" {
			label = "could not read the storage: " + m.storage.err
		}
		items = append(items, boxItem{label: label, static: true})
	}
	foot := "  " + keyHints(t, "↑↓", "select", "enter", "clean or delete", "t", fmt.Sprintf("older than %dd", m.storage.days), "r", "reload", "esc", "close")
	if m.storage.ask != "" {
		rows := m.storageRows()
		q := ""
		if m.storage.sel < len(rows) {
			q = m.question(rows[m.storage.sel])
		}
		verb := "delete"
		if m.storage.dirty {
			q, verb = "Its uncommitted changes will be lost. Delete anyway?", "delete anyway"
		}
		if m.storage.busy {
			verb = "working…"
		}
		foot = "  " + t.Fg(t.Warn).Render(q) + "   " + keyHints(t, "y", verb, "n", "keep")
	}
	title := "Storage"
	if r := m.storage.rep; r != nil {
		title += " · " + text.Bytes(r.Total) + " in " + layout.Tilde(kit.Clean(r.Home))
	}
	return m.overBox(screen, m.floatBox(bw, bh, title, "", items, m.storage.sel, foot), w)
}
