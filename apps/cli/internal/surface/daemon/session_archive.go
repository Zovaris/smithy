package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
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
	if archived && len(l.s.Wakes) > 0 {
		_ = sv.setWakesLocked(l, nil, l.woke)
	}
	if !archived {
		l.s.Updated = time.Now()
	}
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

// SweepArchive archives every session idle longer than sessions.auto_archive and returns how many
// went. A running session, one that comes back by itself, one waiting on a decision and one with a turn in flight stay; a
// restore counts as activity, so a restored session is not archived again at once.
func (sv *Server) SweepArchive() int {
	days, err := config.ArchiveDays(config.Get(config.AutoArchiveKey, "off"))
	if err != nil || days == 0 {
		return 0
	}
	cutoff := cutoffOf(days)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	var ids []string
	for id, l := range sv.sessions {
		if !l.s.Archived && len(l.s.Wakes) == 0 && l.s.Status != StatusWorking && l.s.Status != StatusNeedsYou &&
			(l.runner == nil || l.stopped) && !lastOf(l.s).IsZero() && lastOf(l.s).Before(cutoff) {
			ids = append(ids, id)
		}
	}
	n := 0
	for _, id := range ids {
		l := sv.sessions[id]
		if _, err := sv.appendLocked(KindSessionArchive, id, map[string]bool{"archived": true}); err != nil {
			break
		}
		l.s.Archived = true
		n++
	}
	return n
}

var turnTitle = regexp.MustCompile(`^turn-[0-9]+\.prompt\.md$`)

// ArchiveTurnSessions archives the child sessions older builds announced for each chat turn
// (title turn-<n>.prompt.md under a chat session) and returns how many went.
func (sv *Server) ArchiveTurnSessions() int {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	n := 0
	for id, l := range sv.sessions {
		if l.s.Archived || !turnTitle.MatchString(l.s.Title) || sv.sessions[l.s.Parent] == nil {
			continue
		}
		if _, err := sv.appendLocked(KindSessionArchive, id, map[string]bool{"archived": true}); err != nil {
			break
		}
		l.s.Archived = true
		n++
	}
	return n
}

// RunArchiveSweep runs SweepArchive now and then every interval until ctx ends.
func (sv *Server) RunArchiveSweep(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n := sv.SweepArchive(); n > 0 {
			sv.note("sessions: auto-archived " + strconv.Itoa(n) + " idle session(s)")
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
