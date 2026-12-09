// Package tasktree is the persisted tree of spawned agent tasks: one row per child agent in
// SQLite (table agent_tasks), its A2A-like state, the spawn checks, await, cancel and answer,
// and the standard result a child hands back.
package tasktree

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// State is where a task is. Completed, failed, cancelled and rejected are terminal and never change.
type State string

const (
	Submitted     State = "submitted"
	Working       State = "working"
	InputRequired State = "input_required"
	Completed     State = "completed"
	Failed        State = "failed"
	Cancelled     State = "cancelled"
	Rejected      State = "rejected"
)

// Terminal reports whether s never changes again.
func (s State) Terminal() bool {
	return s == Completed || s == Failed || s == Cancelled || s == Rejected
}

// Task is one spawned agent. Parent is the spawning task ("" for a root spawned by a session);
// Reason says why it was rejected or failed; Attempts records each model tried.
type Task struct {
	ID       string    `json:"id"`
	Parent   string    `json:"parent,omitempty"`
	Depth    int       `json:"depth"`
	Role     string    `json:"role,omitempty"`
	Model    string    `json:"model,omitempty"`
	Prompt   string    `json:"-"`
	Cwd      string    `json:"cwd,omitempty"`
	State    State     `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	Result   string    `json:"result,omitempty"`
	Question string    `json:"question,omitempty"`
	Answer   string    `json:"-"`
	Attempts []string  `json:"attempts,omitempty"`
	PID      int       `json:"-"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
}

// ErrNotFound means no task has the id.
var ErrNotFound = errors.New("no such task")

// Store reads and writes tasks in the smithy database.
type Store struct{ db *sql.DB }

// New is the task store on db (opened by store.Open, which creates the table).
func New(db *sql.DB) *Store { return &Store{db: db} }

const cols = `id, parent, depth, role, model, prompt, cwd, state, reason, result, question, answer, attempts, pid, created_at, updated_at`

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Insert writes a new task.
func (s *Store) Insert(t Task) error {
	now := time.Now()
	att, _ := json.Marshal(nonNil(t.Attempts))
	_, err := s.db.Exec(`INSERT INTO agent_tasks (`+cols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.Parent, t.Depth, t.Role, t.Model, t.Prompt, t.Cwd, string(t.State), t.Reason, t.Result, t.Question, t.Answer, string(att), t.PID, stamp(now), stamp(now))
	return err
}

func nonNil(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

type scanner interface{ Scan(...any) error }

func scanTask(r scanner) (Task, error) {
	var t Task
	var state, att, created, updated string
	if err := r.Scan(&t.ID, &t.Parent, &t.Depth, &t.Role, &t.Model, &t.Prompt, &t.Cwd, &state, &t.Reason, &t.Result, &t.Question, &t.Answer, &att, &t.PID, &created, &updated); err != nil {
		return Task{}, err
	}
	t.State = State(state)
	_ = json.Unmarshal([]byte(att), &t.Attempts)
	t.Created, _ = time.Parse(time.RFC3339Nano, created)
	t.Updated, _ = time.Parse(time.RFC3339Nano, updated)
	return t, nil
}

// Get reads one task.
func (s *Store) Get(id string) (Task, error) {
	t, err := scanTask(s.db.QueryRow(`SELECT `+cols+` FROM agent_tasks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return t, err
}

// Move sets the task's state to to and applies edit, in one transaction, unless the task is
// already terminal; ok is false when it was (or does not exist).
func (s *Store) Move(id string, to State, edit func(*Task)) (ok bool, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	t, err := scanTask(tx.QueryRow(`SELECT `+cols+` FROM agent_tasks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || t.State.Terminal() {
		return false, err
	}
	t.State = to
	if edit != nil {
		edit(&t)
	}
	att, _ := json.Marshal(nonNil(t.Attempts))
	if _, err := tx.Exec(`UPDATE agent_tasks SET state=?, model=?, reason=?, result=?, question=?, answer=?, attempts=?, pid=?, updated_at=? WHERE id=?`,
		string(t.State), t.Model, t.Reason, t.Result, t.Question, t.Answer, string(att), t.PID, stamp(time.Now()), id); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Subtree is id and every task below it, parents before children.
func (s *Store) Subtree(id string) ([]string, error) {
	out := []string{id}
	for i := 0; i < len(out); i++ {
		rows, err := s.db.Query(`SELECT id FROM agent_tasks WHERE parent = ? ORDER BY created_at, id`, out[i])
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var c string
			if err := rows.Scan(&c); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, c)
		}
		rows.Close()
	}
	return out, nil
}

// List is every task in state st, oldest first.
func (s *Store) List(st ...State) ([]Task, error) {
	q := `SELECT ` + cols + ` FROM agent_tasks`
	var args []any
	if len(st) > 0 {
		q += ` WHERE state IN (?` + strings.Repeat(",?", len(st)-1) + `)`
		for _, x := range st {
			args = append(args, string(x))
		}
	}
	rows, err := s.db.Query(q+` ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
