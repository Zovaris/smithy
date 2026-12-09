// Package storage measures what smithy keeps on disk and frees it: the smithy home by kind
// (sessions, plans, smithy.db, logs, caches, binaries), the logs and caches it can clear, and the
// linked worktrees of a project. Every delete stays inside smithy's own folders or a worktree git
// lists for the repo, and never follows a symlink out of them.
package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// DiskUsage is what path takes on disk the way du counts it: allocated blocks, a hard-linked file
// once, symlinks inside not followed. A symlinked path itself is resolved first; a missing one is 0.
func DiskUsage(path string) int64 {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		path = r
	}
	return du(path)
}

// du is DiskUsage without resolving path: a symlink counts as the link.
func du(path string) int64 {
	var n int64
	seen := map[[2]uint64]bool{}
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		b, key, linked := onDisk(fi)
		if linked {
			if seen[key] {
				return nil
			}
			seen[key] = true
		}
		n += b
		return nil
	})
	return n
}

// Inputs is what Measure reads: the smithy home, the plans folder (it may live elsewhere), the
// folders of downloaded builds outside the home, which session ids are archived, and the memory
// rows' size inside smithy.db.
type Inputs struct {
	Home        string
	Plans       string
	Binaries    []string
	Archived    func(id string) bool
	MemoryBytes int64
	MemoryCount int
}

// LogFiles are the logs ClearLogs empties: the regular *.log files at the top of the smithy home.
func LogFiles(home string) []string {
	es, err := os.ReadDir(home)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range es {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".log") {
			out = append(out, filepath.Join(home, e.Name()))
		}
	}
	return out
}

func dbFiles(home string) []string {
	db := filepath.Join(home, "smithy.db")
	return []string{db, db + "-wal", db + "-shm", db + "-journal"}
}

// Measure is the smithy home by kind. Other is what is left of the home (config, state files,
// folders of their own); Total adds the plans and builds kept outside it. Memory is inside
// smithy.db and is not added twice.
func Measure(in Inputs) api.StorageReport {
	home := in.Home
	if r, err := filepath.EvalSymlinks(home); err == nil {
		home = r
	}
	archived := in.Archived
	if archived == nil {
		archived = func(string) bool { return false }
	}
	act := api.StoragePart{Key: "sessions", Label: "Sessions", Path: filepath.Join(in.Home, "sessions")}
	arch := api.StoragePart{Key: "sessions_archived", Label: "Archived sessions", Path: act.Path, Clean: "sessions"}
	if es, err := os.ReadDir(filepath.Join(home, "sessions")); err == nil {
		for _, e := range es {
			p := &act
			if archived(e.Name()) {
				p = &arch
			}
			p.Count++
			p.Bytes += du(filepath.Join(home, "sessions", e.Name()))
		}
	}
	inHome := act.Bytes + arch.Bytes
	plans := api.StoragePart{Key: "plans", Label: "Plans", Path: in.Plans, Bytes: DiskUsage(in.Plans)}
	if inside(in.Plans, home) {
		inHome += plans.Bytes
	}
	db := api.StoragePart{Key: "db", Label: "smithy.db", Path: filepath.Join(in.Home, "smithy.db"), Clean: "vacuum"}
	for _, f := range dbFiles(home) {
		db.Bytes += du(f)
	}
	logs := api.StoragePart{Key: "logs", Label: "Logs", Path: in.Home, Clean: "logs"}
	for _, f := range LogFiles(home) {
		logs.Bytes += du(f)
		logs.Count++
	}
	caches := api.StoragePart{Key: "caches", Label: "Caches", Path: filepath.Join(in.Home, "cache"), Bytes: du(filepath.Join(home, "cache")), Clean: "caches"}
	bins := api.StoragePart{Key: "binaries", Label: "Downloaded binaries", Path: filepath.Join(in.Home, "bin"), Bytes: du(filepath.Join(home, "bin"))}
	inHome += db.Bytes + logs.Bytes + caches.Bytes + bins.Bytes
	for _, b := range in.Binaries {
		if !inside(b, home) {
			bins.Bytes += DiskUsage(b)
		}
	}
	other := api.StoragePart{Key: "other", Label: "Settings and state", Path: in.Home, Bytes: max(du(home)-inHome, 0)}
	mem := api.StoragePart{Key: "memory", Label: "Memory", Bytes: in.MemoryBytes, Count: in.MemoryCount, Within: "smithy.db"}
	r := api.StorageReport{Home: in.Home, Parts: []api.StoragePart{act, arch, plans, db, mem, logs, caches, bins, other}}
	for _, p := range r.Parts {
		if p.Within == "" {
			r.Total += p.Bytes
		}
	}
	return r
}

// ClearLogs empties the logs at the top of the smithy home in place (the daemon keeps appending
// to its own); a symlink is never opened.
func ClearLogs(home string) (api.StorageFreed, error) {
	f := api.StorageFreed{Action: "logs"}
	var errs []error
	for _, p := range LogFiles(home) {
		n := du(p)
		w, err := os.OpenFile(p, os.O_WRONLY|os.O_TRUNC|noFollow, 0) // #nosec G304 -- a regular *.log file listed in the smithy home
		if err != nil {
			errs = append(errs, err)
			continue
		}
		_ = w.Close()
		f.Freed += n
		f.Removed++
	}
	return f, errors.Join(errs...)
}

// ClearCaches removes everything inside <home>/cache, never following a link out of it; a cache
// folder that is itself a link is refused.
func ClearCaches(home string) (api.StorageFreed, error) {
	f := api.StorageFreed{Action: "caches"}
	dir := filepath.Join(home, "cache")
	fi, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if !fi.IsDir() {
		return f, errors.New("storage: " + dir + " is not a plain folder; not clearing it")
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return f, err
	}
	var errs []error
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		n := du(p)
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, err)
			continue
		}
		f.Freed += n
		f.Removed++
	}
	return f, errors.Join(errs...)
}

var sessionID = regexp.MustCompile(`^s-[0-9a-f]{1,64}$`)

// RemoveSessionDir removes one session's folder in sessions and returns the space it freed. The
// id must be a session id (s-<hex>), so the path cannot leave sessions; a symlink is unlinked,
// never followed.
func RemoveSessionDir(sessions, id string) (int64, error) {
	if !sessionID.MatchString(id) {
		return 0, errors.New("storage: not a session id: " + id)
	}
	p := filepath.Join(sessions, id)
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return 0, os.Remove(p)
	}
	n := du(p)
	return n, os.RemoveAll(p)
}

// inside reports whether child is root or under it, both resolved.
func inside(child, root string) bool {
	if child == "" || root == "" {
		return false
	}
	r, err := filepath.Rel(real(root), real(child))
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}

// real is p absolute and with its symlinks resolved, as far as it exists.
func real(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if r, err := filepath.EvalSymlinks(a); err == nil {
		return r
	}
	return a
}
