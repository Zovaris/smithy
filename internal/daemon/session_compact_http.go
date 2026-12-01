//go:build harness

package daemon

import "net/http"

func (sv *Server) compactSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	id := r.PathValue("id")
	if err := sv.CompactSession(id); err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
}
