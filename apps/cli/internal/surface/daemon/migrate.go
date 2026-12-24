package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/migrate"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// ImportSession starts a session on agent (default: the usual one) in the folder of a session
// another harness left on this machine, with a short quoted summary of it as its first message.
// ref is the session id or the path of its transcript; dir overrides the folder it recorded.
func (sv *Server) ImportSession(harness, ref, dir, to, by string) (ImportedSession, error) {
	roots := sv.Migrate
	if roots == (migrate.Roots{}) {
		roots = migrate.DefaultRoots()
	}
	src, dg, err := migrate.Load(roots, harness, ref)
	if err != nil {
		if errors.Is(err, migrate.ErrNotFound) {
			return ImportedSession{}, fmt.Errorf("%w: %s", errBadRequest, text.Clean(err.Error()))
		}
		return ImportedSession{}, fmt.Errorf("%w: reading the session: %s", errBadRequest, text.Clean(err.Error()))
	}
	if dir = strings.TrimSpace(dir); dir == "" {
		dir = src.Dir
	}
	if dir == "" {
		return ImportedSession{}, fmt.Errorf("%w: the session records no folder: pass one with dir", errBadRequest)
	}
	var agent, model string
	if to = strings.TrimSpace(to); to != "" {
		if agent, model, err = handoffTarget(to); err != nil {
			return ImportedSession{}, err
		}
	}
	d, err := cleanDir(dir)
	if err != nil {
		return ImportedSession{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	ns, err := sv.newSession("", agent, model, "", d, migrate.Brief(src, dg, d), by, "")
	out := ImportedSession{Session: ns.ID, Harness: src.Harness, Source: src.ID, Resume: src.Resume, Dir: d}
	if err != nil && ns.ID == "" {
		return ImportedSession{}, err
	}
	_, _ = sv.Append(KindSessionNotice, ns.ID, map[string]string{"text": "imported from " + src.Harness + " session " + src.ID + "; resume it there with: " + src.Resume})
	return out, err
}

// listImportable is GET /v1/migrate/sessions?limit=N: the newest sessions of each harness on
// this machine. Their folders and first requests are private, so a read-only device is refused.
func (sv *Server) listImportable(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Smithy-Scope") == ScopeRO {
		writeJSON(w, 403, map[string]string{"error": "this device is read-only; pair it again with smithy pair (no --ro) to import sessions"})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	roots := sv.Migrate
	if roots == (migrate.Roots{}) {
		roots = migrate.DefaultRoots()
	}
	writeJSON(w, 200, map[string]any{"sessions": migrate.List(roots, limit, startedHere())})
}

// startedHere reports the harness sessions smithy opened itself, for its own sessions or for auto
// work: each run leaves its session id next to its log, and a compaction runs in a folder of its own.
func startedHere() func(migrate.Session) bool {
	ids := map[string]bool{}
	for _, pat := range []string{filepath.Join(SessionsDir(), "*", "*"), filepath.Join(auto.SessionsDir(), "*")} {
		files, _ := filepath.Glob(agents.SessionFile(pat + ".log"))
		for _, f := range files {
			ids[agents.ReadSession(strings.TrimSuffix(f, agents.SessionFile("")))] = true
		}
	}
	return func(s migrate.Session) bool {
		return ids[s.ID] || strings.HasPrefix(filepath.Base(s.Dir), compactDir)
	}
}

// importSession is POST /v1/migrate/import {harness?, ref, dir?, to?}.
func (sv *Server) importSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Harness string `json:"harness"`
		Ref     string `json:"ref"`
		Dir     string `json:"dir"`
		To      string `json:"to"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"harness\":…,\"ref\":…,\"dir\":…,\"to\":…}"})
		return
	}
	got, err := sv.ImportSession(req.Harness, req.Ref, req.Dir, req.To, r.Header.Get("X-Smithy-Who"))
	if err != nil && got.Session == "" {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 201, got)
}
