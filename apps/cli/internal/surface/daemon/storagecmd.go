package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// StorageUsage is `smithy storage`'s help.
const StorageUsage = `usage: smithy storage [--days N] [--json]
       smithy storage clean <sessions|vacuum|logs|caches> [--days N] [--yes]
       smithy storage worktrees [--json]
       smithy storage worktrees rm <path> [--yes] [--force]
       smithy storage worktrees merged [<repo>] [--yes]
What smithy keeps on disk, by kind: sessions (active and archived), plans, smithy.db, memory,
logs, caches and downloaded binaries, through the local daemon (started when none runs).
clean frees one kind: sessions deletes the archived sessions older than --days (30), vacuum
compacts smithy.db, logs empties the logs, caches clears ~/.smithy/cache. worktrees lists the
linked worktrees of every project smithy knows, with size, branch, PR state and whether they
merged; rm deletes one, merged deletes every merged one that is clean. Every delete asks once
and prints the space it freed; --yes answers for you. A worktree with uncommitted changes asks
a second time, and with --yes needs --force too. Settings > Storage in the web shows the same.`

// StorageEnv is what StorageCmd talks to; tests pass their own daemon and answers.
type StorageEnv struct {
	// Client reaches the daemon; nil starts or finds the local one.
	Client   func() (*Client, error)
	In       io.Reader
	TTY      bool
	Out, Err io.Writer
}

// startedClient is the running local daemon, started in the background when none runs.
func startedClient() (*Client, error) {
	i, _, err := Ensure(Running, func() (*Info, error) {
		if !LocalDaemonOn() {
			return nil, errors.New("client.local_daemon is off: start it with smithy daemon --bg")
		}
		port, err := ConfigPort()
		if err != nil {
			return nil, err
		}
		life, _, err := ConfigLifecycle()
		if err != nil {
			return nil, err
		}
		return StartBackground(port, life, nil)
	})
	if err != nil {
		return nil, err
	}
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		return nil, err
	}
	return &Client{Base: i.URL(), Token: tok}, nil
}

type storageFlags struct {
	days             int
	json, yes, force bool
	pos              []string
}

func parseStorage(args []string) (storageFlags, error) {
	f := storageFlags{days: pruneDays}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			f.json = true
		case a == "--yes" || a == "-y":
			f.yes = true
		case a == "--force":
			f.force = true
		case a == "--days" || strings.HasPrefix(a, "--days="):
			v, ok := strings.CutPrefix(a, "--days=")
			if !ok {
				if i+1 >= len(args) {
					return f, errors.New("--days needs a number")
				}
				i++
				v = args[i]
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return f, errors.New("--days must be 0 or more")
			}
			f.days = n
		case strings.HasPrefix(a, "-"):
			return f, fmt.Errorf("unknown flag %s", a)
		default:
			f.pos = append(f.pos, a)
		}
	}
	return f, nil
}

// StorageCmd runs `smithy storage`.
func StorageCmd(args []string, e StorageEnv) int {
	if e.Out == nil {
		e.Out = os.Stdout
	}
	if e.Err == nil {
		e.Err = os.Stderr
	}
	if e.In == nil {
		e.In = os.Stdin
	}
	if e.Client == nil {
		e.Client = startedClient
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Fprintln(e.Out, StorageUsage)
			return 0
		}
	}
	f, err := parseStorage(args)
	if err != nil {
		fmt.Fprintln(e.Err, "smithy storage:", err)
		fmt.Fprintln(e.Err, StorageUsage)
		return 2
	}
	s := &storageRun{env: e, f: f, in: bufio.NewReader(e.In)}
	switch {
	case len(f.pos) == 0:
		return s.report()
	case f.pos[0] == "clean" && len(f.pos) == 2:
		return s.clean(f.pos[1])
	case f.pos[0] == "worktrees" && len(f.pos) == 1:
		return s.worktrees()
	case f.pos[0] == "worktrees" && f.pos[1] == "rm" && len(f.pos) == 3:
		return s.rm(f.pos[2])
	case f.pos[0] == "worktrees" && f.pos[1] == "merged" && len(f.pos) <= 3:
		return s.merged(f.pos[2:])
	}
	fmt.Fprintln(e.Err, StorageUsage)
	return 2
}

type storageRun struct {
	env StorageEnv
	f   storageFlags
	in  *bufio.Reader
	c   *Client
}

func (s *storageRun) fail(err error) int {
	fmt.Fprintln(s.env.Err, "smithy storage:", text.FirstLine(err.Error()))
	return 1
}

func (s *storageRun) client() (*Client, context.Context, context.CancelFunc, error) {
	if s.c == nil {
		c, err := s.env.Client()
		if err != nil {
			return nil, nil, nil, err
		}
		s.c = c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	return s.c, ctx, cancel, nil
}

// confirm asks q once; --yes answers yes, and with no terminal and no --yes it refuses.
func (s *storageRun) confirm(q string) (bool, error) {
	if s.f.yes {
		return true, nil
	}
	if !s.env.TTY {
		return false, errors.New("nothing deleted: run it in a terminal to confirm, or pass --yes")
	}
	fmt.Fprint(s.env.Out, q+" [y/N] ")
	l, _ := s.in.ReadString('\n')
	l = strings.ToLower(strings.TrimSpace(l))
	return l == "y" || l == "yes", nil
}

func (s *storageRun) printJSON(v any) int {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Fprintln(s.env.Out, string(b))
	return 0
}

func (s *storageRun) report() int {
	c, ctx, cancel, err := s.client()
	if err != nil {
		return s.fail(err)
	}
	defer cancel()
	r, err := c.Storage(ctx, s.f.days)
	if err != nil {
		return s.fail(err)
	}
	if s.f.json {
		return s.printJSON(r)
	}
	fmt.Fprintf(s.env.Out, "smithy keeps %s in %s\n", text.Bytes(r.Total), layout.Tilde(r.Home))
	for _, p := range r.Parts {
		meta := ""
		switch {
		case p.Within != "":
			meta = "inside " + p.Within
		case p.Key == "sessions_archived":
			meta = fmt.Sprintf("%d, %d older than %d days", p.Count, r.Prunable, r.Days)
		case p.Count > 0:
			meta = strconv.Itoa(p.Count)
		}
		hint := ""
		if p.Clean != "" {
			hint = "smithy storage clean " + p.Clean
		}
		fmt.Fprintf(s.env.Out, "  %-20s %9s  %-28s %s\n", p.Label, text.Bytes(p.Bytes), meta, hint)
	}
	fmt.Fprintln(s.env.Out, "worktrees: smithy storage worktrees")
	return 0
}

func (s *storageRun) clean(action string) int {
	c, ctx, cancel, err := s.client()
	if err != nil {
		return s.fail(err)
	}
	defer cancel()
	var q string
	switch action {
	case "sessions":
		r, err := c.Storage(ctx, s.f.days)
		if err != nil {
			return s.fail(err)
		}
		if r.Prunable == 0 {
			fmt.Fprintf(s.env.Out, "no archived session is older than %d days\n", s.f.days)
			return 0
		}
		q = fmt.Sprintf("Delete %s older than %d days?", text.Plural(r.Prunable, "archived session", "archived sessions"), s.f.days)
	case "vacuum":
		q = "Compact smithy.db now?"
	case "logs":
		q = "Empty smithy's logs?"
	case "caches":
		q = "Clear smithy's caches?"
	default:
		fmt.Fprintln(s.env.Err, "smithy storage: clean takes sessions, vacuum, logs or caches")
		return 2
	}
	ok, err := s.confirm(q)
	if err != nil {
		return s.fail(err)
	}
	if !ok {
		fmt.Fprintln(s.env.Out, "kept everything")
		return 0
	}
	fr, err := c.StorageClean(ctx, action, s.f.days)
	if err != nil {
		return s.fail(err)
	}
	s.freed(fr)
	return 0
}

func (s *storageRun) freed(f api.StorageFreed) {
	fmt.Fprintf(s.env.Out, "freed %s (%s)\n", text.Bytes(f.Freed), text.Plural(f.Removed, "item", "items"))
	for _, k := range f.Kept {
		fmt.Fprintln(s.env.Out, "kept", k)
	}
}

func (s *storageRun) worktrees() int {
	c, ctx, cancel, err := s.client()
	if err != nil {
		return s.fail(err)
	}
	defer cancel()
	l, err := c.StorageWorktrees(ctx)
	if err != nil {
		return s.fail(err)
	}
	if s.f.json {
		return s.printJSON(l)
	}
	if len(l.Repos) == 0 {
		fmt.Fprintln(s.env.Out, "no git projects yet: smithy lists the worktrees of the projects it knows")
		return 0
	}
	for _, r := range l.Repos {
		var total int64
		for _, w := range r.Worktrees {
			total += w.Bytes
		}
		fmt.Fprintf(s.env.Out, "%s  %s  %s, %s\n", r.Name, layout.Tilde(r.Repo), text.Plural(len(r.Worktrees), "worktree", "worktrees"), text.Bytes(total))
		if r.Error != "" {
			fmt.Fprintln(s.env.Out, "  "+r.Error)
		}
		for _, w := range r.Worktrees {
			var tags []string
			if w.PR != nil {
				tags = append(tags, fmt.Sprintf("#%d %s", w.PR.Number, strings.ToLower(w.PR.State)))
			} else if w.Merged {
				tags = append(tags, "merged")
			}
			for _, t := range []struct {
				on   bool
				word string
			}{{w.Dirty, "uncommitted"}, {w.Locked, "locked"}, {w.Busy, "in use"}, {w.Here, "smithy runs here"}} {
				if t.on {
					tags = append(tags, t.word)
				}
			}
			branch := w.Branch
			if branch == "" {
				branch = "(detached)"
			}
			fmt.Fprintf(s.env.Out, "  %-32s %-7s %9s  %-24s %s\n", branch, w.Kind, text.Bytes(w.Bytes), strings.Join(tags, ", "), layout.Tilde(w.Path))
		}
	}
	auto := "off"
	if l.Auto {
		auto = "on"
	}
	fmt.Fprintf(s.env.Out, "auto-remove merged worktrees: %s (smithy config set %s true)\n", auto, AutoRemoveKey)
	return 0
}

// owner is the listed repo that holds the worktree at path.
func owner(l api.StorageWorktrees, path string) (api.StorageRepo, api.StorageWorktree, bool) {
	want, err := filepath.Abs(path)
	if err != nil {
		return api.StorageRepo{}, api.StorageWorktree{}, false
	}
	if r, err := filepath.EvalSymlinks(want); err == nil {
		want = r
	}
	for _, r := range l.Repos {
		for _, w := range r.Worktrees {
			if w.Path == want {
				return r, w, true
			}
		}
	}
	return api.StorageRepo{}, api.StorageWorktree{}, false
}

func (s *storageRun) rm(path string) int {
	c, ctx, cancel, err := s.client()
	if err != nil {
		return s.fail(err)
	}
	defer cancel()
	l, err := c.StorageWorktrees(ctx)
	if err != nil {
		return s.fail(err)
	}
	r, w, ok := owner(l, path)
	if !ok {
		return s.fail(fmt.Errorf("%s is not a listed worktree of a project smithy knows (smithy storage worktrees)", path))
	}
	name := w.Branch
	if name == "" {
		name = filepath.Base(w.Path)
	}
	yes, err := s.confirm(fmt.Sprintf("Delete worktree %s (%s)? The branch stays.", name, text.Bytes(w.Bytes)))
	if err != nil {
		return s.fail(err)
	}
	if !yes {
		fmt.Fprintln(s.env.Out, "kept", layout.Tilde(w.Path))
		return 0
	}
	force := false
	if w.Dirty {
		switch {
		case s.f.yes && !s.f.force:
			return s.fail(fmt.Errorf("%s has uncommitted changes: add --force to delete it anyway", name))
		case s.f.yes:
			force = true
		default:
			fmt.Fprint(s.env.Out, "It has uncommitted changes that will be lost. Delete anyway? [y/N] ")
			l, _ := s.in.ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(l)); a != "y" && a != "yes" {
				fmt.Fprintln(s.env.Out, "kept", layout.Tilde(w.Path))
				return 0
			}
			force = true
		}
	}
	f, err := c.RemoveWorktree(ctx, api.StorageRemove{Repo: r.Repo, Path: w.Path, Force: force})
	if err != nil {
		return s.fail(err)
	}
	s.freed(f)
	return 0
}

func (s *storageRun) merged(repo []string) int {
	c, ctx, cancel, err := s.client()
	if err != nil {
		return s.fail(err)
	}
	defer cancel()
	l, err := c.StorageWorktrees(ctx)
	if err != nil {
		return s.fail(err)
	}
	var picked []api.StorageRepo
	n, size := 0, int64(0)
	for _, r := range l.Repos {
		if len(repo) == 1 {
			want, _ := filepath.Abs(repo[0])
			if rr, err := filepath.EvalSymlinks(want); err == nil {
				want = rr
			}
			if r.Repo != want {
				continue
			}
		}
		k := 0
		for _, w := range r.Worktrees {
			if w.Merged && !w.Dirty && !w.Locked && !w.Busy && !w.Here {
				k++
				size += w.Bytes
			}
		}
		if k > 0 {
			picked = append(picked, r)
			n += k
		}
	}
	if n == 0 {
		fmt.Fprintln(s.env.Out, "no merged worktree to delete")
		return 0
	}
	yes, err := s.confirm(fmt.Sprintf("Delete %s (%s)?", text.Plural(n, "merged worktree", "merged worktrees"), text.Bytes(size)))
	if err != nil {
		return s.fail(err)
	}
	if !yes {
		fmt.Fprintln(s.env.Out, "kept everything")
		return 0
	}
	var total api.StorageFreed
	for _, r := range picked {
		f, err := c.RemoveWorktree(ctx, api.StorageRemove{Repo: r.Repo, Merged: true})
		if err != nil {
			return s.fail(err)
		}
		total.Freed += f.Freed
		total.Removed += f.Removed
		total.Kept = append(total.Kept, f.Kept...)
	}
	s.freed(total)
	return 0
}
