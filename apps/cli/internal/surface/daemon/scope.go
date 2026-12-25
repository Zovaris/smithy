package daemon

import (
	"net/http"
	"path/filepath"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// scope is one project a view narrows to (?dir=): its folder, the repo names it holds (its own,
// and a parent folder's repos one level down) and its sessions.
type scope struct {
	root     string
	names    map[string]bool
	sessions map[string]bool
}

func newScope(dir string, ss []Session) *scope {
	root := ProjectRoot(dir)
	sc := &scope{root: root, names: map[string]bool{filepath.Base(root): true}, sessions: map[string]bool{}}
	for _, r := range ChildRepos(root) {
		sc.names[filepath.Base(r)] = true
	}
	for _, s := range ss {
		if s.Dir != "" && InProject(s.Dir, root) {
			sc.sessions[s.ID] = true
		}
	}
	return sc
}

// scopeOf is the request's ?dir= scope: nil for every project (no dir), errUnknownFolder for a
// folder the daemon does not know, so a remote client cannot probe other folders.
func (sv *Server) scopeOf(r *http.Request) (*scope, error) {
	q := r.URL.Query().Get("dir")
	if q == "" {
		return nil, nil
	}
	d, ok := folderDir(q)
	if !ok || !sv.knownFolder(d) {
		return nil, errUnknownFolder
	}
	sv.mu.Lock()
	ss := make([]Session, 0, len(sv.sessions))
	for _, l := range sv.sessions {
		ss = append(ss, l.s)
	}
	sv.mu.Unlock()
	return newScope(d, ss), nil
}

// scoped writes 403 for an unknown ?dir= and reports false.
func (sv *Server) scoped(w http.ResponseWriter, r *http.Request) (*scope, bool) {
	sc, err := sv.scopeOf(r)
	if err != nil {
		writeJSON(w, 403, map[string]string{"error": err.Error()})
		return nil, false
	}
	return sc, true
}

func (sc *scope) in(dir string) bool { return dir != "" && InProject(dir, sc.root) }

// taskDir reports a task dir of this project: inside it, or its repo's plans folder.
func (sc *scope) taskDir(dir string) bool {
	if sc.in(dir) {
		return true
	}
	rel, err := filepath.Rel(layout.PlansHome(), dir)
	return err == nil && filepath.IsLocal(rel) && sc.names[firstPart(rel)]
}

func firstPart(rel string) string {
	for {
		d := filepath.Dir(rel)
		if d == "." || d == rel {
			return rel
		}
		rel = d
	}
}

func (sc *scope) plans(ps []PlanInfo) []PlanInfo {
	return slices.DeleteFunc(ps, func(p PlanInfo) bool { return !sc.names[p.Repo] })
}

// events keeps the events of this project's sessions; the rest name no project.
func (sc *scope) events(es []events.Event) []events.Event {
	return slices.DeleteFunc(es, func(e events.Event) bool { return !sc.sessions[e.Session] })
}

// workflows keeps this project's and the ones with no folder, which run wherever they are started.
func (sc *scope) workflows(ws []workflow.Info) []workflow.Info {
	return slices.DeleteFunc(ws, func(w workflow.Info) bool { return w.Dir != "" && !sc.in(w.Dir) })
}

func (sc *scope) schedules(ss []workflow.SchedInfo) []workflow.SchedInfo {
	return slices.DeleteFunc(ss, func(s workflow.SchedInfo) bool { return s.Dir != "" && !sc.in(s.Dir) })
}

// snapshot narrows the forge stats to this project: its repos' batch items, task dirs and
// worktrees, its sessions' questions and events.
func (sc *scope) snapshot(s stats.Snapshot) stats.Snapshot {
	var bs []stats.Batch
	for _, b := range s.Batches {
		b.Items = slices.DeleteFunc(slices.Clone(b.Items), func(it stats.Item) bool { return !sc.names[it.Repo] })
		if len(b.Items) > 0 {
			bs = append(bs, b)
		}
	}
	s.Batches = bs
	s.Tasks = slices.DeleteFunc(s.Tasks, func(t stats.TaskList) bool { return !sc.taskDir(t.Dir) })
	s.Worktrees = slices.DeleteFunc(s.Worktrees, func(w stats.Worktree) bool { return !sc.in(w.Path) })
	s.Waiting = slices.DeleteFunc(s.Waiting, func(w stats.Waiting) bool { return !sc.sessions[w.Session] })
	s.Sessions = slices.DeleteFunc(s.Sessions, func(x stats.Session) bool { return !sc.sessions[x.ID] })
	mine := map[string]bool{}
	for _, b := range bs {
		mine[b.Name] = true
	}
	s.Events = slices.DeleteFunc(s.Events, func(e events.Event) bool { return !sc.sessions[e.Session] && !mine[e.Batch] })
	s.Repo = filepath.Base(sc.root)
	return s
}
