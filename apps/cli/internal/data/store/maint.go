package store

import (
	"strings"
)

// Path is the database file Open was given.
func (s *Store) Path() string { return s.path }

// DeleteSessions removes every event of the sessions ids (Settings > Storage pruning archived
// sessions) and returns how many rows went. An empty id is skipped: it would match the events of
// no session.
func (s *Store) DeleteSessions(ids []string) (int64, error) {
	var keep []any
	for _, id := range ids {
		if id != "" {
			keep = append(keep, id)
		}
	}
	if len(keep) == 0 {
		return 0, nil
	}
	res, err := s.db.Exec(`DELETE FROM events WHERE session IN (?`+strings.Repeat(",?", len(keep)-1)+`)`, keep...) //nolint:gosec // G202: only ? placeholders are joined; ids are bound
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Checkpoint moves the WAL into the database file and empties it.
func (s *Store) Checkpoint() error {
	_, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// Vacuum rebuilds the database file without its free pages, then empties the WAL.
func (s *Store) Vacuum() error {
	if _, err := s.db.Exec(`VACUUM`); err != nil {
		return err
	}
	return s.Checkpoint()
}

// MemoryBytes is the size of the memory rows' text and embeddings, and how many there are.
func (s *Store) MemoryBytes() (int64, int, error) {
	var b int64
	var n int
	err := s.db.QueryRow(`SELECT COALESCE(SUM(LENGTH(body) + LENGTH(tags) + LENGTH(topic_key) + COALESCE(LENGTH(embedding), 0)), 0), COUNT(*) FROM memories`).Scan(&b, &n)
	return b, n, err
}
