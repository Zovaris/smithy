package daemon

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/pty"
)

type hookTokens struct {
	mu sync.Mutex
	m  map[string]string
}

func (h *hookTokens) issue(task string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.m == nil {
		h.m = map[string]string{}
	}
	h.m[task] = tok
	return tok
}

func (h *hookTokens) check(task, tok string) bool {
	h.mu.Lock()
	want, ok := h.m[task]
	h.mu.Unlock()
	return ok && tok != "" && subtle.ConstantTimeCompare([]byte(want), []byte(tok)) == 1
}

func (h *hookTokens) revokeIf(task, tok string) {
	h.mu.Lock()
	if h.m[task] == tok {
		delete(h.m, task)
	}
	h.mu.Unlock()
}

func (h *hookTokens) revoke(task string) {
	h.mu.Lock()
	delete(h.m, task)
	h.mu.Unlock()
}

// IssueHook makes the token a PTY child posts to /v1/hooks/<task> with; it is valid for that task
// only, until the task reports done or RevokeHook ends it.
func (sv *Server) IssueHook(task string) string { return sv.taskHooks.issue(task) }

// RevokeHook ends task's hook token (the task became terminal some other way).
func (sv *Server) RevokeHook(task string) { sv.taskHooks.revoke(task) }

type hookSetter interface {
	SetHook(issue func() (env []string, revoke func()))
}

func (sv *Server) hookEnv(id string) ([]string, func()) {
	if sv.HookBase == "" {
		return nil, func() {}
	}
	tok := sv.IssueHook(id)
	return []string{pty.URLEnv + "=" + sv.HookBase + "/v1/hooks/" + id, pty.TokenEnv + "=" + tok}, func() { sv.taskHooks.revokeIf(id, tok) }
}

var hookStatus = map[string]string{"working": StatusWorking, "waiting": StatusNeedsYou, "done": StatusDone}

func (sv *Server) taskHook(w http.ResponseWriter, r *http.Request, task string) {
	notFound := func() { writeJSON(w, 404, map[string]string{"error": "not found"}) }
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || !net.ParseIP(host).IsLoopback() || viaTunnel(r) {
		notFound()
		return
	}
	if task == "" || strings.Contains(task, "/") || !sv.taskHooks.check(task, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) {
		notFound()
		return
	}
	b, err := readAllCapped(w, r, 4<<10)
	if err != nil {
		writeJSON(w, 413, map[string]string{"error": "body up to 4 KiB"})
		return
	}
	var body struct {
		State  string `json:"state"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(b, &body) != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be JSON"})
		return
	}
	status, ok := hookStatus[body.State]
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "state: working, waiting or done"})
		return
	}
	sv.mu.Lock()
	l := sv.sessions[task]
	if l != nil {
		sv.setStatusLocked(task, status, body.Detail)
	}
	sv.mu.Unlock()
	if l == nil {
		sv.taskHooks.revoke(task)
		notFound()
		return
	}
	if status == StatusDone {
		sv.taskHooks.revoke(task)
	}
	w.WriteHeader(204)
}
