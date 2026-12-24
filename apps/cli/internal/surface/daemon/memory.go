package daemon

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/memory"
)

// MemoryView is GET /v1/memory: the memories that match, the proposals waiting and the
// projects this daemon knows (id and folder), for the TUI and web Memory pages.
type MemoryView struct {
	Memories  []memory.Memory `json:"memories"`
	Proposals []memory.Memory `json:"proposals"`
	Projects  []MemoryProject `json:"projects"`
	// PinnedOver: the project's pinned memories take over half the block, so not all are sure to show.
	PinnedOver bool `json:"pinned_over,omitempty"`
}

// MemoryProject is one project's memory id and folder.
type MemoryProject struct {
	ID  string `json:"id"`
	Dir string `json:"dir"`
}

func (sv *Server) memoryProject(r *http.Request) string {
	q := r.URL.Query()
	if d := q.Get("dir"); d != "" {
		return memory.ProjectID(d)
	}
	return q.Get("project")
}

func (sv *Server) listMemory(w http.ResponseWriter, r *http.Request) {
	m := memory.New(sv.st)
	q := r.URL.Query()
	project, scope := sv.memoryProject(r), q.Get("scope")
	var v MemoryView
	var err error
	if text := strings.TrimSpace(q.Get("q")); text != "" {
		v.Memories, err = m.Search(memory.Query{Text: text, Project: project, Scope: scope, Limit: 50, NoUse: true}, memory.Source{User: true})
	} else {
		v.Memories, err = m.List(memory.Filter{Scope: scope, Project: project, Status: memory.Active, Limit: 500})
	}
	if err == nil {
		v.Proposals, err = m.List(memory.Filter{Status: memory.Proposed, Limit: 200})
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	v.PinnedOver = project != "" && m.PinnedOver(project, memory.Budget)
	v.Projects = []MemoryProject{}
	for _, p := range Projects().Projects {
		v.Projects = append(v.Projects, MemoryProject{ID: memory.ProjectID(p.Dir), Dir: p.Dir})
	}
	writeJSON(w, 200, v)
}

type memoryReq struct {
	Scope    string `json:"scope"`
	Project  string `json:"project"`
	Dir      string `json:"dir"`
	Topic    string `json:"topic_key"`
	Body     string `json:"body"`
	Tags     string `json:"tags"`
	Markdown string `json:"markdown"`
}

func readMemoryReq(w http.ResponseWriter, r *http.Request, limit int64) (memoryReq, bool) {
	var req memoryReq
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return req, false
	}
	if r.ContentLength == 0 && r.Method == http.MethodPost {
		return req, true
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be a JSON memory"})
		return req, false
	}
	if req.Dir != "" {
		req.Project = memory.ProjectID(req.Dir)
	}
	return req, true
}

// addMemory is POST /v1/memory: the user saves a memory (active, never a proposal).
func (sv *Server) addMemory(w http.ResponseWriter, r *http.Request) {
	req, ok := readMemoryReq(w, r, 8<<10)
	if !ok {
		return
	}
	m, _, err := memory.New(sv.st).Add(memory.Memory{Scope: req.Scope, Project: req.Project, Topic: req.Topic, Body: req.Body, Tags: req.Tags}, memory.Source{User: true})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, m)
}

func memoryID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "id must be a memory number"})
		return 0, false
	}
	return id, true
}

// editMemory is PUT /v1/memory/{id}: new body and tags.
func (sv *Server) editMemory(w http.ResponseWriter, r *http.Request) {
	id, ok := memoryID(w, r)
	if !ok {
		return
	}
	req, ok := readMemoryReq(w, r, 8<<10)
	if !ok {
		return
	}
	m, err := memory.New(sv.st).Update(id, req.Body, req.Tags, memory.Source{User: true})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, m)
}

// forgetMemory is DELETE /v1/memory/{id}.
func (sv *Server) forgetMemory(w http.ResponseWriter, r *http.Request) {
	id, ok := memoryID(w, r)
	if !ok {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := memory.New(sv.st).Forget(id, memory.Source{User: true}); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"forgotten": id})
}

// decideMemory is POST /v1/memory/{id}/{approve|reject|pin|unpin|restore|unreject}: the user's
// answer to a proposal, a pin that puts the memory first in every block, or the undo of a forget
// or a reject.
func (sv *Server) decideMemory(w http.ResponseWriter, r *http.Request) {
	id, ok := memoryID(w, r)
	if !ok {
		return
	}
	if _, ok := readMemoryReq(w, r, 1<<10); !ok {
		return
	}
	m := memory.New(sv.st)
	switch r.PathValue("op") {
	case "approve":
		x, err := m.Approve(id)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, x)
	case "pin", "unpin":
		x, err := m.Pin(id, r.PathValue("op") == "pin")
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, x)
	case "reject":
		if err := m.Reject(id); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"rejected": id})
	case "restore", "unreject":
		to := memory.Active
		if r.PathValue("op") == "unreject" {
			to = memory.Proposed
		}
		if err := m.Restore(id, to); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"restored": id})
	default:
		writeJSON(w, 404, map[string]string{"error": "approve, reject, pin, unpin, restore or unreject"})
	}
}

// exportMemory is GET /v1/memory/export?scope=user|project: the markdown export.
func (sv *Server) exportMemory(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if scope != memory.User && scope != memory.Project {
		writeJSON(w, 400, map[string]string{"error": "scope is user or project"})
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+scope+`.md"`)
	_, _ = memory.New(sv.st).Export(scope, w)
}

// importMemory is POST /v1/memory/import {"markdown": …, "dir"|"project": …}: an export file
// read back as the user's; project fills project memories that name none.
func (sv *Server) importMemory(w http.ResponseWriter, r *http.Request) {
	req, ok := readMemoryReq(w, r, 1<<20)
	if !ok {
		return
	}
	ms, err := memory.Parse(strings.NewReader(req.Markdown))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	a, u, s, err := memory.New(sv.st).Import(ms, req.Project)
	if err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error(), "added": a, "updated": u, "skipped": s})
		return
	}
	writeJSON(w, 200, map[string]int{"added": a, "updated": u, "skipped": s})
}
