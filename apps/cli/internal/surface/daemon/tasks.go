package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

func card(t tasks.Task) TaskCard {
	c := TaskCard{File: t.File, NN: t.NN, Title: t.Title, Status: t.Status, Blockers: t.Blockers}
	if t.PR != "-" {
		c.PR = t.PR
	}
	if (strings.HasPrefix(c.PR, "https://") || strings.HasPrefix(c.PR, "http://")) && !strings.ContainsAny(c.PR, " \t") {
		c.PRURL = c.PR
	}
	if c.Blockers == nil {
		c.Blockers = []string{}
	}
	return c
}

// boardOf reads the task lists of the project at dir ("" is the default project, else the first).
func boardOf(dir string) TaskBoard {
	if dir == "" {
		l := Projects()
		dir = l.Default
		if dir == "" && len(l.Projects) > 0 {
			dir = l.Projects[0].Dir
		}
	}
	b := TaskBoard{Project: dir, Statuses: tasks.Statuses, Lists: []TaskList{}}
	if dir == "" {
		return b
	}
	b.Lists = append(b.Lists, taskLists(dir, "")...)
	if !fsx.Exists(filepath.Join(dir, ".git")) {
		for _, r := range ChildRepos(dir) {
			for _, l := range taskLists(r, filepath.Base(r)+"/") {
				l.Project = dir
				b.Lists = append(b.Lists, l)
			}
		}
	}
	return b
}

// boardOfAll is every known project's task lists, each named <project>/<list>.
func boardOfAll(ks []Known) TaskBoard {
	b := TaskBoard{Statuses: tasks.Statuses, Lists: []TaskList{}}
	for _, k := range ks {
		if k.Git {
			b.Lists = append(b.Lists, taskLists(k.Dir, k.Name+"/")...)
		}
	}
	return b
}

// taskLists is the task dirs of one folder, their names after prefix.
func taskLists(dir, prefix string) []TaskList {
	var out []TaskList
	for _, d := range tasks.DirsIn(dir) {
		l := TaskList{Dir: d, Project: dir, Name: prefix + filepath.Base(d), Tasks: []TaskCard{}}
		for _, t := range tasks.Load(d) {
			l.Tasks = append(l.Tasks, card(t))
			if fi, err := os.Stat(t.File); err == nil && fi.ModTime().After(l.Updated) {
				l.Updated = fi.ModTime()
			}
		}
		out = append(out, l)
	}
	return out
}

// knownTaskFile reports whether file is a task file inside a task dir of a project the board
// shows, saved or known (l.Known): the board moves cards there and nowhere else.
func knownTaskFile(l ProjectList, file string) bool {
	if !filepath.IsAbs(file) || !tasks.IsTaskFile(filepath.Base(file)) {
		return false
	}
	f := filepath.Clean(file)
	if real, err := filepath.EvalSymlinks(f); err == nil {
		f = real
	}
	var dirs []string
	for _, p := range l.Projects {
		dirs = append(dirs, p.Dir)
	}
	for _, k := range l.Known {
		if k.Git {
			dirs = append(dirs, k.Dir)
		}
	}
	return slices.ContainsFunc(dirs, func(d string) bool { return slices.Contains(tasks.DirsIn(d), filepath.Dir(f)) })
}

func (sv *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("all") != "" {
		writeJSON(w, 200, boardOfAll(sv.withKnown(Projects()).Known))
		return
	}
	writeJSON(w, 200, boardOf(r.URL.Query().Get("project")))
}

// moveTask is PUT /v1/tasks/status: a card moved on the board, written to the task file's Status line.
func (sv *Server) moveTask(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		File   string `json:"file"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"file\":…,\"status\":…}"})
		return
	}
	if !slices.Contains(tasks.Statuses, req.Status) {
		writeJSON(w, 400, map[string]string{"error": "status must be one of todo, doing, done, dropped"})
		return
	}
	if !knownTaskFile(sv.withKnown(Projects()), req.File) {
		writeJSON(w, 400, map[string]string{"error": "not a task file of a project on this daemon"})
		return
	}
	t, err := tasks.Set(req.File, []string{"Status=" + req.Status})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, card(t))
}
