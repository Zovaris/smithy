//go:build harness

package daemon

import (
	"encoding/json"
	"net/http"
)

// KindSessionArchive records a session archived or brought back ({archived}).
const KindSessionArchive = "session_archive"

// SetSessionArchived archives or unarchives a session; the store keeps it either way.
func (sv *Server) SetSessionArchived(id string, archived bool) (Session, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return Session{}, errNoSession
	}
	if l.s.Archived == archived {
		return l.s, nil
	}
	if _, err := sv.appendLocked(KindSessionArchive, id, map[string]bool{"archived": archived}); err != nil {
		return Session{}, err
	}
	l.s.Archived = archived
	return l.s, nil
}

func (sv *Server) archiveSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Archived *bool `json:"archived"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil || req.Archived == nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"archived\":true|false}"})
		return
	}
	s, err := sv.SetSessionArchived(r.PathValue("id"), *req.Archived)
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, s)
}
