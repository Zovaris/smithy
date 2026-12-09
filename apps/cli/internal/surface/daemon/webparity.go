package daemon

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const (
	shellTimeout  = 2 * time.Minute
	imageMaxBytes = 32 << 20
)

// writeGuard is localOnly plus sameOrigin: what writes files or runs commands on this machine.
func writeGuard(w http.ResponseWriter, r *http.Request) bool {
	if !localOnly(w, r) {
		return false
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return false
	}
	return true
}

// sessionShell is POST /v1/sessions/{id}/shell {cmd, background}: a `!cmd`, run as a daemon job
// with the user's shell in the session folder. The run comes back here (200) and lands in the
// transcript as a session_shell event, so every client and a reopened chat show it; it never
// reaches the agent. With background, past shell.background_after, or when the client goes away,
// the answer is 202 {id, running} and the event comes when the job ends.
func (sv *Server) sessionShell(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) {
		return
	}
	var req struct {
		Cmd        string `json:"cmd"`
		Background bool   `json:"background"`
	}
	if !readBody(w, r, &req, `{"cmd":…}`) {
		return
	}
	sv.mu.Lock()
	l := sv.sessions[r.PathValue("id")]
	dir := ""
	if l != nil {
		dir = l.s.Dir
	}
	sv.mu.Unlock()
	if l == nil {
		sessionErr(w, errNoSession)
		return
	}
	if strings.TrimSpace(req.Cmd) == "" {
		writeJSON(w, 400, map[string]string{"error": "cmd is empty"})
		return
	}
	j := sv.StartJob(JobSpec{Session: r.PathValue("id"), Cmd: req.Cmd, Dir: dir})
	if !req.Background {
		after := sv.jobAfter()
		t := time.NewTimer(cmp.Or(after, shellTimeout))
		defer t.Stop()
		select {
		case <-j.Done():
		case <-r.Context().Done():
		case <-t.C:
			if after == 0 {
				j.Stop()
				<-j.Done()
			}
		}
	}
	if !j.Background() {
		<-j.Done()
		writeJSON(w, 200, j.Run())
		return
	}
	writeJSON(w, 202, ShellRun{ID: j.ID(), Cmd: req.Cmd, Dir: dir, Running: true})
}

type pastes struct {
	mu  sync.Mutex
	dir string
}

// PasteRoot holds one folder of pasted images per daemon run.
func PasteRoot() string { return filepath.Join(layout.Home(), "pastes") }

// ClosePastes removes this daemon run's pasted images.
func (sv *Server) ClosePastes() {
	sv.pastes.mu.Lock()
	defer sv.pastes.mu.Unlock()
	if sv.pastes.dir != "" {
		_ = os.RemoveAll(sv.pastes.dir)
		sv.pastes.dir = ""
	}
}

// SweepPastes removes paste folders under root untouched for maxAge, left by a daemon that did
// not exit cleanly.
func SweepPastes(root string, maxAge time.Duration) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range ents {
		fi, err := e.Info()
		if err == nil && e.IsDir() && time.Since(fi.ModTime()) > maxAge {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

var imageExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// saveImage is POST /v1/images {data: base64}: a pasted or dropped image saved 0600 in this daemon run's
// folder under PasteRoot; the path goes into the next message the way the TUI's ctrl+v attaches one.
func (sv *Server) saveImage(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) {
		return
	}
	var req struct {
		Data []byte `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, imageMaxBytes/3*4+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"data":base64}, at most 32 MiB`})
		return
	}
	ext := imageExt[http.DetectContentType(req.Data)]
	if ext == "" {
		writeJSON(w, 400, map[string]string{"error": "not a png, jpeg, gif or webp image"})
		return
	}
	sv.pastes.mu.Lock()
	defer sv.pastes.mu.Unlock()
	if sv.pastes.dir == "" {
		err := os.MkdirAll(PasteRoot(), 0o700)
		if err == nil {
			sv.pastes.dir, err = os.MkdirTemp(PasteRoot(), "run-")
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
			return
		}
	}
	p := filepath.Join(sv.pastes.dir, fmt.Sprintf("paste-%d%s", time.Now().UnixNano(), ext))
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.Write(req.Data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]string{"path": p})
}

// addServer is POST /v1/servers {join} or {name, url, code}: `smithy join` from the web. It
// reaches the daemon a join string (or a URL and code) names, pairs and saves it in
// servers.json; a daemon that needs a code it was not given answers 409 {needs_code}.
func (sv *Server) addServer(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) {
		return
	}
	var req struct{ Name, URL, Code, Join string }
	if !readBody(w, r, &req, `{"join":…} or {"name":…,"url":…,"code":…}`) {
		return
	}
	if sv.ServersFile == "" {
		writeJSON(w, 503, map[string]string{"error": "saved servers are off"})
		return
	}
	inv, err := remote.ParseInvite(cmp.Or(req.Join, req.URL), strings.TrimSpace(req.Code))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	if n := strings.TrimSpace(req.Name); n != "" {
		inv.Name = n
	}
	me, _ := os.Hostname()
	if me == "" {
		me = "web"
	}
	s, err := remote.Join(r.Context(), sv.ServersFile, inv, me, false)
	if errors.Is(err, remote.ErrNeedsCode) {
		writeJSON(w, 409, map[string]any{"error": err.Error(), "needs_code": true, "name": inv.Name})
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]string{"name": s.Name, "url": s.URL})
}

// removeServer is DELETE /v1/servers/{name}.
func (sv *Server) removeServer(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if sv.ServersFile == "" {
		writeJSON(w, 503, map[string]string{"error": "saved servers are off"})
		return
	}
	if err := remote.Remove(sv.ServersFile, r.PathValue("name")); err != nil {
		writeJSON(w, 404, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]bool{"found": true})
}
