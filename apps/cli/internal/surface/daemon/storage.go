package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/storage"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// pruneDays is how old an archived session must be before the sessions clean removes it, unless
// the request names its own.
const pruneDays = 30

// AutoRemoveKey turns on removing merged clean worktrees on their own.
const AutoRemoveKey = "git.worktree_auto_remove"

// autoRemove is AutoRemoveKey from the user's own settings: a cloned repo cannot turn on deletes.
func autoRemove() bool {
	v, _ := config.UserGet(AutoRemoveKey, "false")
	return v == "true"
}

// prunable are the archived sessions last active before cutoff with no turn running.
func (sv *Server) prunableLocked(cutoff time.Time) []string {
	var ids []string
	for id, l := range sv.sessions {
		if l.s.Archived && l.s.Status != StatusWorking && (l.runner == nil || l.stopped) && lastOf(l.s).Before(cutoff) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func cutoffOf(days int) time.Time { return time.Now().Add(-time.Duration(days) * 24 * time.Hour) }

// StorageReport is GET /v1/storage: the smithy home by kind and how many archived sessions are
// older than days.
func (sv *Server) StorageReport(days int) api.StorageReport {
	sv.mu.Lock()
	archived := map[string]bool{}
	for id, l := range sv.sessions {
		if l.s.Archived {
			archived[id] = true
		}
	}
	prunable := len(sv.prunableLocked(cutoffOf(days)))
	sv.mu.Unlock()
	mb, mn, _ := sv.st.MemoryBytes()
	r := storage.Measure(storage.Inputs{Home: layout.Home(), Plans: layout.PlansHome(), Binaries: []string{layout.VersionsDir(), layout.DevDir()},
		Archived: func(id string) bool { return archived[id] }, MemoryBytes: mb, MemoryCount: mn})
	r.Prunable, r.Days, r.AutoClean = prunable, days, autoRemove()
	return r
}

// PruneSessions removes the archived sessions older than days: their events and their folders.
func (sv *Server) PruneSessions(days int) (api.StorageFreed, error) {
	f := api.StorageFreed{Action: "sessions"}
	sv.mu.Lock()
	ids := sv.prunableLocked(cutoffOf(days))
	if len(ids) == 0 {
		sv.mu.Unlock()
		return f, nil
	}
	if _, err := sv.st.DeleteSessions(ids); err != nil {
		sv.mu.Unlock()
		return f, err
	}
	for _, id := range ids {
		delete(sv.sessions, id)
	}
	sv.sorted = nil
	sv.mu.Unlock()
	var errs []error
	for _, id := range ids {
		n, err := storage.RemoveSessionDir(SessionsDir(), id)
		if err != nil {
			errs = append(errs, err)
		}
		f.Freed += n
		f.Removed++
	}
	return f, errors.Join(errs...)
}

func (sv *Server) dbBytes() int64 {
	var n int64
	for _, s := range []string{"", "-wal", "-shm"} {
		n += storage.DiskUsage(sv.st.Path() + s)
	}
	return n
}

// Vacuum compacts smithy.db and reports what it gave back.
func (sv *Server) Vacuum() (api.StorageFreed, error) {
	before := sv.dbBytes()
	err := sv.st.Vacuum()
	return api.StorageFreed{Action: "vacuum", Freed: max(before-sv.dbBytes(), 0)}, err
}

func (sv *Server) storageReport(w http.ResponseWriter, r *http.Request) {
	days := pruneDays
	if d := r.URL.Query().Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 0 || n > 36500 {
			writeJSON(w, 400, map[string]string{"error": "days must be a whole number of days, 0 or more"})
			return
		}
		days = n
	}
	writeJSON(w, 200, sv.StorageReport(days))
}

func (sv *Server) storageClean(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	req := api.StorageClean{Days: -2}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"action":"sessions|vacuum|logs|caches","days":N}`})
		return
	}
	var f api.StorageFreed
	var err error
	switch req.Action {
	case "sessions":
		if req.Days == -2 {
			req.Days = pruneDays
		}
		if req.Days < 0 || req.Days > 36500 {
			writeJSON(w, 400, map[string]string{"error": "days must be 0 or more"})
			return
		}
		f, err = sv.PruneSessions(req.Days)
	case "vacuum":
		f, err = sv.Vacuum()
	case "logs":
		f, err = storage.ClearLogs(layout.Home())
	case "caches":
		f, err = storage.ClearCaches(layout.Home())
	default:
		writeJSON(w, 400, map[string]string{"error": "action must be sessions, vacuum, logs or caches"})
		return
	}
	if err != nil {
		sv.note("storage " + req.Action + ": " + err.Error())
		if f.Removed == 0 && f.Freed == 0 {
			writeJSON(w, 500, map[string]string{"error": text.FirstLine(err.Error())})
			return
		}
		f.Kept = append(f.Kept, text.FirstLine(err.Error()))
	}
	sv.note("storage " + req.Action + ": freed " + text.Bytes(f.Freed))
	writeJSON(w, 200, f)
}

// lister is the worktree lister for this daemon: sessions at work make their worktree busy, and
// the daemon's own folder is never removed.
func (sv *Server) lister() storage.Lister {
	here, _ := os.Getwd()
	return storage.Lister{PRs: sv.StoragePRs, Here: here, Busy: func(path string) bool {
		sv.mu.Lock()
		var dirs []string
		for _, l := range sv.sessions {
			if !l.s.Archived && l.s.Dir != "" && (l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou || (l.runner != nil && !l.stopped)) {
				dirs = append(dirs, l.s.Dir)
			}
		}
		sv.mu.Unlock()
		for _, d := range dirs {
			if r, err := filepath.EvalSymlinks(d); err == nil {
				d = r
			}
			if InProject(d, path) {
				return true
			}
		}
		return false
	}}
}

// note logs s when the daemon has a log.
func (sv *Server) note(s string) {
	if sv.log != nil {
		sv.log(s)
	}
}

// storageRepos are the main checkouts of the projects the daemon knows, once each: only their
// worktrees are listed or removed.
func (sv *Server) storageRepos(l storage.Lister) []string {
	var dirs []string
	for _, k := range sv.withKnown(Projects()).Known {
		if k.Git {
			dirs = append(dirs, k.Dir)
		}
		dirs = append(dirs, k.Repos...)
	}
	var out []string
	for _, d := range dirs {
		if top, err := l.Top(d); err == nil && !slices.Contains(out, top) {
			out = append(out, top)
		}
	}
	return out
}

func (sv *Server) storageWorktrees(w http.ResponseWriter, r *http.Request) {
	l := sv.lister()
	repos := sv.storageRepos(l)
	out := api.StorageWorktrees{Repos: make([]api.StorageRepo, len(repos)), Auto: autoRemove()}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, repo := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out.Repos[i] = l.List(repo)
		}()
	}
	wg.Wait()
	writeJSON(w, 200, out)
}

func (sv *Server) removeWorktree(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req api.StorageRemove
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil || req.Repo == "" || (req.Path == "") == !req.Merged {
		writeJSON(w, 400, map[string]string{"error": `body must be {"repo":…,"path":…,"force":bool} or {"repo":…,"merged":true}`})
		return
	}
	l := sv.lister()
	top, err := filepath.EvalSymlinks(req.Repo)
	if err != nil || !filepath.IsAbs(top) || !slices.Contains(sv.storageRepos(l), top) {
		writeJSON(w, 403, map[string]string{"error": "not a project this daemon knows: " + req.Repo})
		return
	}
	if req.Merged {
		f := l.RemoveMerged(top, false)
		sv.note("storage: removed " + strconv.Itoa(f.Removed) + " merged worktree(s) of " + top + ", freed " + text.Bytes(f.Freed))
		writeJSON(w, 200, f)
		return
	}
	n, err := l.Remove(top, req.Path, req.Force)
	switch {
	case errors.Is(err, storage.ErrDirty):
		writeJSON(w, 409, map[string]any{"error": err.Error(), "dirty": true})
	case errors.Is(err, storage.ErrBusy), errors.Is(err, storage.ErrLocked):
		writeJSON(w, 409, map[string]string{"error": err.Error()})
	case errors.Is(err, storage.ErrNotListed):
		writeJSON(w, 404, map[string]string{"error": err.Error()})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": text.FirstLine(err.Error())})
	default:
		sv.note("storage: removed worktree " + filepath.Clean(req.Path) + ", freed " + text.Bytes(n))
		writeJSON(w, 200, api.StorageFreed{Action: "worktree", Freed: n, Removed: 1})
	}
}

// SweepWorktrees removes every known project's merged clean worktrees when git.worktree_auto_remove
// is on, and returns how many went.
func (sv *Server) SweepWorktrees() int {
	if !autoRemove() {
		return 0
	}
	l := sv.lister()
	n := 0
	for _, repo := range sv.storageRepos(l) {
		f := l.RemoveMerged(repo, true)
		if f.Removed > 0 {
			sv.note("storage: auto-removed " + strconv.Itoa(f.Removed) + " merged worktree(s) of " + repo + ", freed " + text.Bytes(f.Freed))
		}
		n += f.Removed
	}
	return n
}

// RunWorktreeSweep runs SweepWorktrees every interval until ctx ends.
func (sv *Server) RunWorktreeSweep(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			sv.SweepWorktrees()
		}
	}
}
