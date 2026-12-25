// Package store is the SQLite database (docs/adr/0009): an append-only
// events log and the schema migrations later tables add to.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the sqlite driver for database/sql

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// Event is one row of the events log. Seq and Time are set by Append.
type Event struct {
	Seq     int64           `json:"seq"`
	Time    time.Time       `json:"time"`
	Kind    string          `json:"kind"`
	Session string          `json:"session,omitempty"`
	Data    json.RawMessage `json:"data"`
}

// Store is an open database.
type Store struct {
	db   *sql.DB
	path string
	ins  *sql.Stmt // the events insert, prepared once: every append reuses it instead of re-parsing SQL
}

const insertEvent = `INSERT INTO events (time, kind, session, data) VALUES (?, ?, ?, ?)`

// migrations run in order, once each; append new ones, never edit a shipped one.
var migrations = []string{
	`CREATE TABLE events (
		seq     INTEGER PRIMARY KEY AUTOINCREMENT,
		time    TEXT NOT NULL,
		kind    TEXT NOT NULL,
		session TEXT NOT NULL DEFAULT '',
		data    TEXT NOT NULL DEFAULT 'null'
	)`,
	`CREATE TABLE tasks (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		title            TEXT NOT NULL,
		body             TEXT NOT NULL DEFAULT '',
		state            TEXT NOT NULL DEFAULT 'todo' CHECK (state IN ('todo','in_progress','blocked','review','done','canceled')),
		priority         INTEGER NOT NULL DEFAULT 0,
		labels           TEXT NOT NULL DEFAULT '[]',
		blocked_by       TEXT NOT NULL DEFAULT '[]',
		pr_urls          TEXT NOT NULL DEFAULT '[]',
		branch           TEXT NOT NULL DEFAULT '',
		claimed_by       TEXT NOT NULL DEFAULT '',
		claim_expires_at TEXT NOT NULL DEFAULT '',
		created_at       TEXT NOT NULL,
		updated_at       TEXT NOT NULL,
		linear_id        TEXT UNIQUE,
		linear_updated_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE task_map (
		task_id      INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		source       TEXT NOT NULL,
		ext_id       TEXT NOT NULL,
		ext_key      TEXT NOT NULL DEFAULT '',
		pushed_state TEXT NOT NULL DEFAULT '',
		pushed_prs   TEXT NOT NULL DEFAULT '[]',
		PRIMARY KEY (source, ext_id),
		UNIQUE (task_id, source)
	)`,
	`CREATE TABLE sync_cursors (source TEXT PRIMARY KEY, cursor TEXT NOT NULL)`,
	`CREATE TABLE memories (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		scope          TEXT NOT NULL CHECK (scope IN ('user','project')),
		project        TEXT NOT NULL DEFAULT '',
		topic_key      TEXT NOT NULL DEFAULT '',
		body           TEXT NOT NULL,
		tags           TEXT NOT NULL DEFAULT '',
		status         TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','proposed','forgotten')),
		source_agent   TEXT NOT NULL DEFAULT '',
		source_session TEXT NOT NULL DEFAULT '',
		created_at     TEXT NOT NULL,
		updated_at     TEXT NOT NULL,
		last_used_at   TEXT NOT NULL DEFAULT '',
		use_count      INTEGER NOT NULL DEFAULT 0,
		embedding      BLOB
	)`,
	`CREATE UNIQUE INDEX memories_topic ON memories (scope, project, topic_key) WHERE topic_key <> '' AND status = 'active'`,
	`CREATE VIRTUAL TABLE memories_fts USING fts5 (body, tags, topic_key, content = 'memories', content_rowid = 'id', tokenize = 'porter unicode61')`,
	`CREATE TRIGGER memories_ai AFTER INSERT ON memories BEGIN
		INSERT INTO memories_fts (rowid, body, tags, topic_key) VALUES (new.id, new.body, new.tags, new.topic_key);
	END`,
	`CREATE TRIGGER memories_ad AFTER DELETE ON memories BEGIN
		INSERT INTO memories_fts (memories_fts, rowid, body, tags, topic_key) VALUES ('delete', old.id, old.body, old.tags, old.topic_key);
	END`,
	`CREATE TRIGGER memories_au AFTER UPDATE OF body, tags, topic_key ON memories BEGIN
		INSERT INTO memories_fts (memories_fts, rowid, body, tags, topic_key) VALUES ('delete', old.id, old.body, old.tags, old.topic_key);
		INSERT INTO memories_fts (rowid, body, tags, topic_key) VALUES (new.id, new.body, new.tags, new.topic_key);
	END`,
	`DROP TABLE memories_fts`,
	`CREATE VIRTUAL TABLE memories_fts USING fts5 (body, tags, topic_key, content = 'memories', content_rowid = 'id', tokenize = 'porter unicode61 remove_diacritics 2')`,
	`INSERT INTO memories_fts (memories_fts) VALUES ('rebuild')`,
	`ALTER TABLE memories ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`,
	`CREATE TABLE IF NOT EXISTS notices (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		key      TEXT NOT NULL UNIQUE,
		time     TEXT NOT NULL,
		kind     TEXT NOT NULL,
		server   TEXT NOT NULL DEFAULT '',
		session  TEXT NOT NULL DEFAULT '',
		title    TEXT NOT NULL,
		text     TEXT NOT NULL DEFAULT '',
		url      TEXT NOT NULL DEFAULT '',
		decision TEXT NOT NULL DEFAULT '',
		answered TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS notice_reads (
		reader TEXT NOT NULL,
		notice INTEGER NOT NULL REFERENCES notices(id) ON DELETE CASCADE,
		PRIMARY KEY (reader, notice)
	)`,
	`CREATE TABLE IF NOT EXISTS model_uses (
		id    INTEGER PRIMARY KEY AUTOINCREMENT,
		time  TEXT NOT NULL,
		model TEXT NOT NULL,
		role  TEXT NOT NULL,
		ok    INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS model_uses_pair ON model_uses (model, role)`,
	`CREATE TABLE IF NOT EXISTS model_suggestions (
		model TEXT NOT NULL,
		role  TEXT NOT NULL,
		state TEXT NOT NULL,
		PRIMARY KEY (model, role)
	)`,
	`CREATE TABLE IF NOT EXISTS agent_tasks (
		id         TEXT PRIMARY KEY,
		parent     TEXT NOT NULL DEFAULT '',
		depth      INTEGER NOT NULL,
		role       TEXT NOT NULL DEFAULT '',
		model      TEXT NOT NULL DEFAULT '',
		prompt     TEXT NOT NULL DEFAULT '',
		cwd        TEXT NOT NULL DEFAULT '',
		state      TEXT NOT NULL CHECK (state IN ('submitted','working','input_required','completed','failed','cancelled','rejected')),
		reason     TEXT NOT NULL DEFAULT '',
		result     TEXT NOT NULL DEFAULT '',
		question   TEXT NOT NULL DEFAULT '',
		answer     TEXT NOT NULL DEFAULT '',
		attempts   TEXT NOT NULL DEFAULT '[]',
		pid        INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS agent_tasks_parent ON agent_tasks (parent)`,
	`ALTER TABLE agent_tasks ADD COLUMN token TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE agent_tasks ADD COLUMN runner_start TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN linear_status TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN linear_left TEXT NOT NULL DEFAULT ''`,
}

// DefaultPath is <smithy home>/smithy.db.
func DefaultPath() string { return filepath.Join(layout.Home(), "smithy.db") }

// Open opens (creating if needed) the database at path in WAL mode and applies pending migrations.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if s.ins, err = db.Prepare(insertEvent); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// DB is the underlying database, for packages that own tables here (board).
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error {
	_ = s.ins.Close()
	return s.db.Close()
}

func (s *Store) migrate() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS migrations (version INTEGER PRIMARY KEY, applied TEXT NOT NULL)`); err != nil {
		return err
	}
	var v int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM migrations`).Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("store: database schema %d is newer than this smithy (%d); update smithy", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		if _, err := tx.Exec(migrations[i]); err != nil {
			return fmt.Errorf("store: migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO migrations (version, applied) VALUES (?, ?)`, i+1, now()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Version is the number of migrations applied.
func (s *Store) Version() (int, error) {
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM migrations`).Scan(&v)
	return v, err
}

// Append writes e and returns its seq. Empty Data is stored as null; invalid JSON is refused.
func (s *Store) Append(e Event) (int64, error) {
	data := []byte(e.Data)
	if len(data) == 0 {
		data = []byte("null")
	}
	if !json.Valid(data) {
		return 0, errors.New("store: event data is not valid JSON")
	}
	res, err := s.ins.Exec(now(), e.Kind, e.Session, string(data))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Since returns every event with seq > after, oldest first.
func (s *Store) Since(after int64) ([]Event, error) {
	var out []Event
	err := s.Each(after, func(e Event) error {
		out = append(out, e)
		return nil
	})
	return out, err
}

// Each calls fn on every event with seq > after, oldest first, without holding them all at once;
// an error from fn stops it.
func (s *Store) Each(after int64, fn func(Event) error) error {
	return s.scan(fn, `SELECT seq, time, kind, session, data FROM events WHERE seq > ? ORDER BY seq`, after)
}

// EachBut is Each without the kinds named, which the database passes over without handing them out.
func (s *Store) EachBut(after int64, kinds []string, fn func(Event) error) error {
	args := []any{after}
	for _, k := range kinds {
		args = append(args, k)
	}
	return s.scan(fn, `SELECT seq, time, kind, session, data FROM events WHERE seq > ? AND kind NOT IN (`+strings.TrimPrefix(strings.Repeat(",?", len(kinds)), ",")+`) ORDER BY seq`, args...) //nolint:gosec // G202: only ? placeholders are joined; kinds are bound
}

// LastSeq is the newest event's seq, 0 when there is none.
func (s *Store) LastSeq() (seq int64, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&seq)
	return seq, err
}

// SessionEvents returns session's events with seq <= through, oldest first.
func (s *Store) SessionEvents(session string, through int64) ([]Event, error) {
	var out []Event
	err := s.scan(func(e Event) error {
		out = append(out, e)
		return nil
	}, `SELECT seq, time, kind, session, data FROM events WHERE session = ? AND seq <= ? ORDER BY seq`, session, through)
	return out, err
}

func (s *Store) scan(fn func(Event) error, query string, args ...any) error {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		var ts, data string
		if err := rows.Scan(&e.Seq, &ts, &e.Kind, &e.Session, &data); err != nil {
			return err
		}
		if e.Time, err = time.Parse(time.RFC3339Nano, ts); err != nil {
			return err
		}
		e.Data = json.RawMessage(data)
		if err := fn(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// Cursor is the saved position of source (sync_cursors), "" when none.
func (s *Store) Cursor(source string) (string, error) {
	var c string
	err := s.db.QueryRow(`SELECT cursor FROM sync_cursors WHERE source = ?`, source).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return c, err
}

// AppendCursor writes e and saves source's cursor in one transaction, so a reader that resumes
// from the cursor never appends the same input twice. A nil e only saves the cursor.
func (s *Store) AppendCursor(e *Event, source, cursor string) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var seq int64
	if e != nil {
		data := []byte(e.Data)
		if len(data) == 0 {
			data = []byte("null")
		}
		if !json.Valid(data) {
			return 0, errors.New("store: event data is not valid JSON")
		}
		res, err := tx.Stmt(s.ins).Exec(now(), e.Kind, e.Session, string(data))
		if err != nil {
			return 0, err
		}
		if seq, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(`INSERT INTO sync_cursors (source, cursor) VALUES (?, ?) ON CONFLICT(source) DO UPDATE SET cursor = excluded.cursor`, source, cursor); err != nil {
		return 0, err
	}
	return seq, tx.Commit()
}
