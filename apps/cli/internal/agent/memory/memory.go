// Package memory is smithy's memory mode (docs/adr/0017): short facts and preferences in the
// harness store, in two scopes (user and project), searched with SQLite FTS5 and injected into
// every launched agent as a delimited data block. Every change is also an event in the log.
package memory

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// Scopes and statuses.
const (
	User    = "user"
	Project = "project"

	Active    = "active"
	Proposed  = "proposed"
	Forgotten = "forgotten"
)

// Limits on one memory.
const (
	MaxBody  = 1 << 10
	MaxTags  = 200
	MaxTopic = 100
)

// Memory is one row of the memories table. Embedding is reserved for a later retriever
// (TK-116) and is never read or written yet.
type Memory struct {
	ID       int64     `json:"id"`
	Scope    string    `json:"scope"`
	Project  string    `json:"project,omitempty"`
	Topic    string    `json:"topic_key,omitempty"`
	Body     string    `json:"body"`
	Tags     string    `json:"tags,omitempty"`
	Status   string    `json:"status"`
	Agent    string    `json:"source_agent,omitempty"`
	Session  string    `json:"source_session,omitempty"`
	Created  time.Time `json:"created_at"`
	Updated  time.Time `json:"updated_at"`
	LastUsed time.Time `json:"last_used_at,omitzero"`
	Uses     int       `json:"use_count"`
	Pinned   bool      `json:"pinned,omitempty"`
}

// Source says who writes: the user (CLI, TUI, web, import) or an agent through MCP. Agents
// write project memories directly; their user-scope writes become proposals.
type Source struct {
	Agent   string
	Session string
	User    bool
}

// Store is the memories table over an open store, searched through a Retriever.
type Store struct {
	st   *store.Store
	db   *sql.DB
	R    Retriever
	mu   sync.Mutex
	seen map[int64]bool
}

// New opens the memories of st with the FTS5 retriever.
func New(st *store.Store) *Store {
	return &Store{st: st, db: st.DB(), R: FTS{DB: st.DB()}}
}

var clock = time.Now

func now() string { return clock().UTC().Format(time.RFC3339Nano) }

var (
	private    = regexp.MustCompile(`(?is)<private>.*?</private>`)
	delimiter  = regexp.MustCompile(`(?i)smithy\s*[_‐-―−-]\s*memory`)
	lineHead   = regexp.MustCompile(`(?i)\[\s*(user|project)\s*#`)
	topicShape = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]*$`)
)

// visible drops invisible format characters (zero-width spaces, joiners, bidi marks) and maps
// fullwidth ASCII to ASCII, so a lookalike can't slip a delimiter past the checks.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		}
		return r
	}, s)
}

// Clean checks one memory's text before it is stored: <private>…</private> parts are dropped,
// a secret is refused (proof's scan rules), and so is the block delimiter, control
// characters and anything past the size caps.
func Clean(body, tags, topic string) (string, string, string, error) {
	body = strings.TrimSpace(private.ReplaceAllString(body, ""))
	tags = strings.TrimSpace(tags)
	topic = strings.ToLower(strings.TrimSpace(topic))
	switch {
	case body == "":
		return "", "", "", errors.New("memory: body is empty")
	case len(body) > MaxBody:
		return "", "", "", fmt.Errorf("memory: body is longer than %d bytes; save one short fact", MaxBody)
	case len(tags) > MaxTags:
		return "", "", "", fmt.Errorf("memory: tags are longer than %d bytes", MaxTags)
	case len(topic) > MaxTopic || topic != "" && !topicShape.MatchString(topic):
		return "", "", "", errors.New("memory: topic_key is a short slug like db/choice (a-z 0-9 . _ / -)")
	}
	if strings.ContainsAny(tags, "\n\r") {
		return "", "", "", errors.New("memory: tags are one line")
	}
	for _, s := range []string{body, tags} {
		if strings.IndexFunc(s, func(r rune) bool { return (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f }) >= 0 {
			return "", "", "", errors.New("memory: control characters are not allowed")
		}
		if delimiter.MatchString(visible(s)) {
			return "", "", "", errors.New("memory: text may not contain the smithy-memory delimiter")
		}
		if lineHead.MatchString(visible(s)) {
			return "", "", "", errors.New("memory: text may not imitate a memory line ([user #N] or [project #N])")
		}
	}
	if r := proof.Secret(body + "\n" + tags + "\n" + topic); r != "" {
		return "", "", "", fmt.Errorf("memory: refused, it looks like a secret (%s); never save keys or tokens", r)
	}
	if r := proof.Redact(body); r != body {
		return "", "", "", errors.New("memory: refused, it looks like it holds a secret; never save keys or tokens")
	}
	return body, tags, topic, nil
}

const cols = `id, scope, project, topic_key, body, tags, status, source_agent, source_session, created_at, updated_at, last_used_at, use_count, pinned`

func scan(rows interface{ Scan(...any) error }) (Memory, error) {
	var m Memory
	var c, u, l string
	err := rows.Scan(&m.ID, &m.Scope, &m.Project, &m.Topic, &m.Body, &m.Tags, &m.Status, &m.Agent, &m.Session, &c, &u, &l, &m.Uses, &m.Pinned)
	if err != nil {
		return m, err
	}
	m.Created, _ = time.Parse(time.RFC3339Nano, c)
	m.Updated, _ = time.Parse(time.RFC3339Nano, u)
	if l != "" {
		m.LastUsed, _ = time.Parse(time.RFC3339Nano, l)
	}
	return m, nil
}

// Get returns memory id.
func (s *Store) Get(id int64) (Memory, error) {
	m, err := scan(s.db.QueryRow(`SELECT `+cols+` FROM memories WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, fmt.Errorf("memory: no memory %d", id)
	}
	return m, err
}

// Filter selects memories for List. Project "" with Scope "" lists every project.
type Filter struct {
	Scope, Project, Status string
	All                    bool // include forgotten ones
	Limit                  int
}

// List returns memories, pinned first, then most used, then newest.
func (s *Store) List(f Filter) ([]Memory, error) {
	q := `SELECT ` + cols + ` FROM memories WHERE 1 = 1`
	var args []any
	if f.Scope != "" {
		q += ` AND scope = ?`
		args = append(args, f.Scope)
	}
	if f.Project != "" {
		q += ` AND (scope = 'user' OR project = ?)`
		args = append(args, f.Project)
	}
	if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, f.Status)
	} else if !f.All {
		q += ` AND status <> 'forgotten'`
	}
	q += ` ORDER BY pinned DESC, use_count DESC, updated_at DESC, id DESC`
	if f.Limit > 0 {
		q += ` LIMIT ?`
		args = append(args, f.Limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Add saves a memory, or updates the active one with the same scope, project and topic_key.
// An agent's user-scope write is stored as a proposal for the user to approve.
func (s *Store) Add(m Memory, src Source) (Memory, string, error) {
	var err error
	if m.Body, m.Tags, m.Topic, err = Clean(m.Body, m.Tags, m.Topic); err != nil {
		return m, "", err
	}
	switch m.Scope {
	case User:
		m.Project = ""
	case Project:
		if m.Project == "" {
			return m, "", errors.New("memory: a project memory needs a project (run inside a repo)")
		}
	default:
		return m, "", errors.New("memory: scope is user or project")
	}
	m.Status = Active
	if m.Scope == User && !src.User {
		m.Status = Proposed
	}
	if m.Topic != "" && m.Status == Active {
		var id int64
		err := s.db.QueryRow(`SELECT id FROM memories WHERE scope = ? AND project = ? AND topic_key = ? AND status = 'active'`, m.Scope, m.Project, m.Topic).Scan(&id)
		if err == nil {
			u, err := s.Update(id, m.Body, m.Tags, src)
			return u, "updated", err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return m, "", err
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return m, "", err
	}
	defer func() { _ = tx.Rollback() }()
	t := now()
	res, err := tx.Exec(`INSERT INTO memories (scope, project, topic_key, body, tags, status, source_agent, source_session, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Scope, m.Project, m.Topic, m.Body, m.Tags, m.Status, src.Agent, src.Session, t, t)
	if err != nil {
		return m, "", err
	}
	if m.ID, err = res.LastInsertId(); err != nil {
		return m, "", err
	}
	kind := "memory.added"
	if m.Status == Proposed {
		kind = "memory.proposed"
	}
	if err := logEvent(tx, kind, src, map[string]any{"id": m.ID, "scope": m.Scope, "project": m.Project, "topic_key": m.Topic, "body": m.Body, "tags": m.Tags}); err != nil {
		return m, "", err
	}
	if err := tx.Commit(); err != nil {
		return m, "", err
	}
	out, err := s.Get(m.ID)
	if m.Status == Proposed {
		return out, "proposed", err
	}
	return out, "added", err
}

// Update replaces a memory's body (and tags when not empty). Agents may not change
// user-scope memories: those change only by the user.
func (s *Store) Update(id int64, body, tags string, src Source) (Memory, error) {
	m, err := s.Get(id)
	if err != nil {
		return m, err
	}
	if m.Status == Forgotten {
		return m, fmt.Errorf("memory: %d is forgotten", id)
	}
	if m.Scope == User && !src.User {
		return m, errors.New("memory: only the user changes user memories; propose a new one with memory_add scope user")
	}
	if tags == "" {
		tags = m.Tags
	}
	if body, tags, _, err = Clean(body, tags, m.Topic); err != nil {
		return m, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return m, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE memories SET body = ?, tags = ?, updated_at = ? WHERE id = ?`, body, tags, now(), id); err != nil {
		return m, err
	}
	if err := logEvent(tx, "memory.updated", src, map[string]any{"id": id, "body": body, "tags": tags, "previous": m.Body}); err != nil {
		return m, err
	}
	if err := tx.Commit(); err != nil {
		return m, err
	}
	return s.Get(id)
}

// Forget soft-deletes a memory (status forgotten); it stays in the table and the log. Agents
// may not forget user-scope memories.
func (s *Store) Forget(id int64, src Source) error {
	m, err := s.Get(id)
	if err != nil {
		return err
	}
	if m.Scope == User && !src.User {
		return errors.New("memory: only the user forgets user memories")
	}
	return s.setStatus(m, Forgotten, "memory.forgotten", src)
}

// Approve turns a proposal into an active memory; a proposal with the topic_key of an active
// memory replaces that memory's body instead. Only the user approves.
func (s *Store) Approve(id int64) (Memory, error) {
	m, err := s.Get(id)
	if err != nil {
		return m, err
	}
	if m.Status != Proposed {
		return m, fmt.Errorf("memory: %d is not a proposal", id)
	}
	src := Source{User: true}
	if m.Topic != "" {
		var cur int64
		err := s.db.QueryRow(`SELECT id FROM memories WHERE scope = ? AND project = ? AND topic_key = ? AND status = 'active'`, m.Scope, m.Project, m.Topic).Scan(&cur)
		if err == nil {
			if err := s.setStatus(m, Forgotten, "memory.approved", src); err != nil {
				return m, err
			}
			return s.Update(cur, m.Body, m.Tags, src)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return m, err
		}
	}
	if err := s.setStatus(m, Active, "memory.approved", src); err != nil {
		return m, err
	}
	return s.Get(id)
}

// Reject drops a proposal (soft delete).
func (s *Store) Reject(id int64) error {
	m, err := s.Get(id)
	if err != nil {
		return err
	}
	if m.Status != Proposed {
		return fmt.Errorf("memory: %d is not a proposal", id)
	}
	return s.setStatus(m, Forgotten, "memory.rejected", Source{User: true})
}

// Restore takes back a Forget (to Active) or a Reject (to Proposed). Only the user restores.
func (s *Store) Restore(id int64, to string) error {
	m, err := s.Get(id)
	if err != nil {
		return err
	}
	if m.Status != Forgotten || to != Active && to != Proposed {
		return fmt.Errorf("memory: %d is not forgotten", id)
	}
	if to == Active && m.Topic != "" {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM memories WHERE scope = ? AND project = ? AND topic_key = ? AND status = 'active'`, m.Scope, m.Project, m.Topic).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("memory: another memory holds the topic %s now", m.Topic)
		}
	}
	return s.setStatus(m, to, "memory.restored", Source{User: true})
}

// Pin puts an active memory first in every block (pin true) or back in the ranking. Only the user pins.
func (s *Store) Pin(id int64, pin bool) (Memory, error) {
	m, err := s.Get(id)
	if err != nil {
		return m, err
	}
	if m.Status != Active {
		return m, fmt.Errorf("memory: %d is not active", id)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return m, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE memories SET pinned = ? WHERE id = ?`, pin, id); err != nil {
		return m, err
	}
	kind := "memory.pinned"
	if !pin {
		kind = "memory.unpinned"
	}
	if err := logEvent(tx, kind, Source{User: true}, map[string]any{"id": id}); err != nil {
		return m, err
	}
	if err := tx.Commit(); err != nil {
		return m, err
	}
	return s.Get(id)
}

// PinnedOver says whether project's pinned memories take more than half of budget, so some
// of them compete with the rest instead of being sure to show.
func (s *Store) PinnedOver(project string, budget int) bool {
	ms, err := s.List(Filter{Project: project, Status: Active})
	if err != nil {
		return false
	}
	n := 0
	for _, m := range ms {
		if m.Pinned {
			n += len(Line(m)) + 1
		}
	}
	return n > budget/2
}

func (s *Store) setStatus(m Memory, status, kind string, src Source) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE memories SET status = ?, updated_at = ? WHERE id = ?`, status, now(), m.ID); err != nil {
		return err
	}
	if err := logEvent(tx, kind, src, map[string]any{"id": m.ID, "scope": m.Scope, "project": m.Project}); err != nil {
		return err
	}
	return tx.Commit()
}

// Search finds active memories for q in the user scope and project (all projects when
// project is ""), best first, and records the use of each hit.
func (s *Store) Search(q Query, src Source) ([]Memory, error) {
	if q.Limit <= 0 {
		q.Limit = 5
	}
	hits, err := s.R.Search(q)
	if err != nil || len(hits) == 0 {
		return []Memory{}, err
	}
	out := make([]Memory, 0, len(hits))
	ids := make([]int64, 0, len(hits))
	for _, h := range hits {
		m, err := s.Get(h)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
		ids = append(ids, h)
	}
	if !q.NoUse {
		s.used(s.fresh(ids), q.Text, src)
	}
	return out, nil
}

// fresh keeps the ids this Store has not counted yet: a run counts each memory once, so a
// search loop can't push its own memories up the block.
func (s *Store) fresh(ids []int64) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[int64]bool{}
	}
	var out []int64
	for _, id := range ids {
		if !s.seen[id] {
			s.seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (s *Store) used(ids []int64, query string, src Source) {
	if len(ids) == 0 {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	t := now()
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE memories SET use_count = use_count + 1, last_used_at = ? WHERE id = ?`, t, id); err != nil {
			return
		}
	}
	if logEvent(tx, "memory.used", src, map[string]any{"ids": ids, "query": proof.Redact(query)}) == nil {
		_ = tx.Commit()
	}
}

func logEvent(tx *sql.Tx, kind string, src Source, data map[string]any) error {
	by := "user"
	if !src.User {
		by = src.Agent
	}
	data["by"] = by
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO events (time, kind, session, data) VALUES (?, ?, ?, ?)`, now(), kind, src.Session, string(b))
	return err
}
