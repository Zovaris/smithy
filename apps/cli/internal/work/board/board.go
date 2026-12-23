// Package board is the built-in tracker: tasks in the SQLite store, a
// `board` source for smithy auto, and a Linear sync by field ownership (Linear owns title,
// body, priority and labels; the harness owns state, claims, PRs and branch).
package board

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// IntakeLabel marks a task planned from a chat idea: smithy auto skips it until a person reviews
// it and removes the label. A task synced from Linear follows auto.Settings.Held, as the linear
// source does, so approving it by status is enough.
const IntakeLabel = auto.IntakeLabel

// States are the task states, in board order.
var States = []string{"todo", "in_progress", "blocked", "review", "done", "canceled"}

// linearType is the Linear workflow state type a harness state is pushed as.
var linearType = map[string]string{"todo": "unstarted", "in_progress": "started", "blocked": "started",
	"review": "started", "done": "completed", "canceled": "canceled"}

var clock = time.Now

// Task is one row of the tasks table. LinearKey (TK-12) is set for tasks synced from Linear.
type Task struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	State        string    `json:"state"`
	Priority     int       `json:"priority"`
	Labels       []string  `json:"labels"`
	BlockedBy    []int64   `json:"blocked_by"`
	PRs          []string  `json:"pr_urls"`
	Branch       string    `json:"branch"`
	ClaimedBy    string    `json:"claimed_by"`
	ClaimExpires time.Time `json:"claim_expires_at"`
	Created      time.Time `json:"created_at"`
	Updated      time.Time `json:"updated_at"`
	LinearID     string    `json:"linear_id,omitempty"`
	LinearKey    string    `json:"linear_key,omitempty"`
	LinearStatus string    `json:"linear_status,omitempty"` // the Linear status name last read or pushed; a local task's own status (Set status)
}

// Board is the tracker over an open store.
type Board struct{ db *sql.DB }

// New wraps st.
func New(st *store.Store) *Board { return &Board{db: st.DB()} }

// stampLayout is fixed width so stored times compare correctly as strings.
const stampLayout = "2006-01-02T15:04:05.000000000Z07:00"

func stamp(t time.Time) string { return t.UTC().Format(stampLayout) }

func js(v any) string {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return "[]"
	}
	return string(b)
}

// Add inserts t as todo (Title required) and returns its id.
func (b *Board) Add(t Task) (int64, error) {
	if strings.TrimSpace(t.Title) == "" {
		return 0, errors.New("board: a task needs a title")
	}
	n := stamp(clock())
	res, err := b.db.Exec(`INSERT INTO tasks (title, body, priority, labels, blocked_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.Title, t.Body, t.Priority, js(t.Labels), js(t.BlockedBy), n, n)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const cols = `t.id, t.title, t.body, t.state, t.priority, t.labels, t.blocked_by, t.pr_urls, t.branch, t.claimed_by,
	t.claim_expires_at, t.created_at, t.updated_at, COALESCE(t.linear_id, ''), COALESCE(m.ext_key, ''), t.linear_status`

const from = ` FROM tasks t LEFT JOIN task_map m ON m.task_id = t.id AND m.source = 'linear'`

func scan(r interface{ Scan(...any) error }) (Task, error) {
	var t Task
	var labels, blocked, prs, exp, created, updated string
	if err := r.Scan(&t.ID, &t.Title, &t.Body, &t.State, &t.Priority, &labels, &blocked, &prs, &t.Branch, &t.ClaimedBy,
		&exp, &created, &updated, &t.LinearID, &t.LinearKey, &t.LinearStatus); err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(labels), &t.Labels)
	_ = json.Unmarshal([]byte(blocked), &t.BlockedBy)
	_ = json.Unmarshal([]byte(prs), &t.PRs)
	t.ClaimExpires, _ = time.Parse(time.RFC3339Nano, exp)
	t.Created, _ = time.Parse(time.RFC3339Nano, created)
	t.Updated, _ = time.Parse(time.RFC3339Nano, updated)
	return t, nil
}

// Get returns task id.
func (b *Board) Get(id int64) (Task, error) {
	t, err := scan(b.db.QueryRow(`SELECT `+cols+from+` WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, fmt.Errorf("board: no task %d", id)
	}
	return t, err
}

// List returns the tasks in state (all when empty), by priority then id. Linear priority 0 is
// "none", so it sorts last.
func (b *Board) List(state string) ([]Task, error) {
	q := `SELECT ` + cols + from
	var args []any
	if state != "" {
		if !slices.Contains(States, state) {
			return nil, fmt.Errorf("board: unknown state %q (known: %s)", state, strings.Join(States, ", "))
		}
		q += ` WHERE t.state = ?`
		args = append(args, state)
	}
	rows, err := b.db.Query(q+` ORDER BY CASE t.priority WHEN 0 THEN 99 ELSE t.priority END, t.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// linearOwned are the fields a Linear task takes only from Linear.
var linearOwned = map[string]bool{"title": true, "body": true, "priority": true, "labels": true, "status": true}

// Set changes fields of task id: state, title, body, priority, labels (comma list), blocked_by
// (comma ids), branch, pr (adds one url) and status, the name auto.statuses and auto.spec_statuses
// match (a person's word: agents get no tool that sets it). Linear-owned fields of a synced task are refused.
func (b *Board) Set(id int64, f map[string]string) error {
	t, err := b.Get(id)
	if err != nil {
		return err
	}
	for k, v := range f {
		if t.LinearID != "" && linearOwned[k] {
			return fmt.Errorf("board: %s of %s is owned by Linear; edit it there", k, t.LinearKey)
		}
		switch k {
		case "state":
			if !slices.Contains(States, v) {
				return fmt.Errorf("board: unknown state %q (known: %s)", v, strings.Join(States, ", "))
			}
			t.State = v
		case "title":
			if strings.TrimSpace(v) == "" {
				return errors.New("board: a task needs a title")
			}
			t.Title = v
		case "body":
			t.Body = v
		case "priority":
			p, err := strconv.Atoi(v)
			if err != nil || p < 0 || p > 4 {
				return fmt.Errorf("board: priority is 0 (none) to 4 (low), Linear's scale, not %q", v)
			}
			t.Priority = p
		case "labels":
			t.Labels = split(v)
		case "blocked_by":
			t.BlockedBy = nil
			for _, x := range split(v) {
				n, err := strconv.ParseInt(strings.TrimPrefix(x, "B-"), 10, 64)
				if err != nil || n == id {
					return fmt.Errorf("board: blocked_by takes other task ids, not %q", x)
				}
				t.BlockedBy = append(t.BlockedBy, n)
			}
		case "branch":
			t.Branch = v
		case "status":
			t.LinearStatus = auto.Clean(v)
		case "pr":
			if !slices.Contains(t.PRs, v) {
				t.PRs = append(t.PRs, v)
			}
		default:
			return fmt.Errorf("board: unknown field %q", k)
		}
	}
	_, err = b.db.Exec(`UPDATE tasks SET state=?, title=?, body=?, priority=?, labels=?, blocked_by=?, branch=?, pr_urls=?, linear_status=?, updated_at=? WHERE id=?`,
		t.State, t.Title, t.Body, t.Priority, js(t.Labels), js(t.BlockedBy), t.Branch, js(t.PRs), t.LinearStatus, stamp(clock()), id)
	return err
}

func split(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Claim gives task id to by for ttl, in one statement: it wins only when the task is
// unclaimed, its claim expired, or by already holds it (a renewal).
func (b *Board) Claim(id int64, by string, ttl time.Duration) error {
	if strings.TrimSpace(by) == "" || ttl <= 0 {
		return errors.New("board: a claim needs a holder and a positive ttl")
	}
	n := clock()
	res, err := b.db.Exec(`UPDATE tasks SET claimed_by=?, claim_expires_at=?, updated_at=? WHERE id=? AND (claimed_by='' OR claimed_by=? OR claim_expires_at < ?)`,
		by, stamp(n.Add(ttl)), stamp(n), id, by, stamp(n))
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		t, err := b.Get(id)
		if err != nil {
			return err
		}
		return fmt.Errorf("board: task %d is claimed by %s until %s", id, t.ClaimedBy, t.ClaimExpires.Local().Format(time.Kitchen))
	}
	return nil
}

// Release drops by's claim on task id.
func (b *Board) Release(id int64, by string) error {
	res, err := b.db.Exec(`UPDATE tasks SET claimed_by='', claim_expires_at='', updated_at=? WHERE id=? AND claimed_by=?`, stamp(clock()), id, by)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return fmt.Errorf("board: task %d is not claimed by %s", id, by)
	}
	return nil
}

// ready reports whether t is new work: todo, unclaimed (or claim expired), every blocker done or canceled.
func (b *Board) ready(t Task) (bool, error) {
	if t.State != "todo" || (t.ClaimedBy != "" && t.ClaimExpires.After(clock())) {
		return false, nil
	}
	for _, id := range t.BlockedBy {
		bt, err := b.Get(id)
		if err != nil {
			continue // a deleted blocker blocks nothing
		}
		if bt.State != "done" && bt.State != "canceled" {
			return false, nil
		}
	}
	return true, nil
}

// Sync pulls Linear changes since the stored cursor, then pushes harness-owned changes. Pull
// updates only Linear-owned fields of linked tasks (and only from a newer updatedAt) and imports
// unlinked issues in linear.states, auto.statuses or auto.spec_statuses as todo; reopen puts a finished task a person
// approved again back to todo; push moves each linked issue whose task state changed to the
// matching Linear state type and attaches new PR urls. Progress lines go to log.
func (b *Board) Sync(lin *linear.Source, log io.Writer) error {
	var cursor string
	_ = b.db.QueryRow(`SELECT cursor FROM sync_cursors WHERE source='linear'`).Scan(&cursor)
	changes, next, err := lin.Changes(cursor)
	if err != nil {
		return err
	}
	for _, c := range changes {
		if err := b.pull(lin, c, log); err != nil {
			return err
		}
	}
	if _, err := b.db.Exec(`INSERT INTO sync_cursors (source, cursor) VALUES ('linear', ?) ON CONFLICT(source) DO UPDATE SET cursor=excluded.cursor`, next); err != nil {
		return err
	}
	if err := b.reopen(lin, log); err != nil {
		return err
	}
	return b.push(lin, log)
}

// reopen is the one case where Linear changes a task's state: its issue left auto.statuses and a
// person moved it back, so a task that is blocked, in review, done or canceled is todo again. One
// in progress waits until it ends, and one whose end Linear was not told yet waits for the push. The
// state counts as pushed, or the push would move the issue out of the status the person chose.
func (b *Board) reopen(lin *linear.Source, log io.Writer) error {
	if len(lin.Settings.Statuses) == 0 {
		return nil
	}
	rows, err := b.db.Query(`SELECT t.id, t.linear_status FROM tasks t JOIN task_map m ON m.task_id = t.id AND m.source = 'linear'
		WHERE t.linear_left <> '' AND t.state IN ('blocked','review','done','canceled') AND m.pushed_state = t.state`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			rows.Close()
			return err
		}
		if lin.Settings.Approved(status) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		tx, err := b.db.Begin()
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE tasks SET state='todo', linear_left='', claimed_by='', claim_expires_at='', updated_at=? WHERE id=?`, stamp(clock()), id)
		if err == nil {
			_, err = tx.Exec(`UPDATE task_map SET pushed_state='todo' WHERE source='linear' AND task_id=?`, id)
		}
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		fmt.Fprintf(log, "board: B-%d approved again in Linear, back to todo\n", id)
	}
	return nil
}

// maxBody caps an imported Linear description; it ends up in a worker's prompt.
const maxBody = auto.MaxBody

func (b *Board) pull(lin *linear.Source, c linear.Change, log io.Writer) error {
	if len(c.Body) > maxBody {
		c.Body = c.Body[:maxBody]
	}
	n := stamp(clock())
	left := c.Status
	if lin.Settings.Approved(left) {
		left = ""
	}
	var id int64
	err := b.db.QueryRow(`SELECT task_id FROM task_map WHERE source='linear' AND ext_id=?`, c.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if !lin.NewWork(c.StateType, c.Status) {
			return nil
		}
		tx, err := b.db.Begin()
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.Exec(`INSERT INTO tasks (title, body, priority, labels, created_at, updated_at, linear_id, linear_updated_at, linear_status) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.Title, c.Body, c.Priority, js(c.Labels), n, n, c.ID, c.UpdatedAt, c.Status)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO task_map (task_id, source, ext_id, ext_key, pushed_state) VALUES (?, 'linear', ?, ?, 'todo')`, id, c.ID, c.Identifier); err != nil {
			return err
		}
		fmt.Fprintf(log, "board: imported %s as B-%d\n", auto.Clean(c.Identifier), id)
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	res, err := b.db.Exec(`UPDATE tasks SET title=?, body=?, priority=?, labels=?, linear_updated_at=?, linear_status=?, linear_left=CASE WHEN ?<>'' THEN ? WHEN state='todo' THEN '' ELSE linear_left END, updated_at=? WHERE id=? AND linear_updated_at < ?`,
		c.Title, c.Body, c.Priority, js(c.Labels), c.UpdatedAt, c.Status, left, left, n, id, c.UpdatedAt)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k > 0 {
		fmt.Fprintf(log, "board: B-%d updated from %s\n", id, auto.Clean(c.Identifier))
	}
	return nil
}

func (b *Board) push(lin *linear.Source, log io.Writer) error {
	rows, err := b.db.Query(`SELECT m.task_id, m.ext_id, m.ext_key, m.pushed_state, m.pushed_prs, t.state, t.pr_urls FROM task_map m JOIN tasks t ON t.id = m.task_id WHERE m.source='linear'`)
	if err != nil {
		return err
	}
	type row struct {
		id                                 int64
		ext, key, pushed, pPRs, state, prs string
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.ext, &r.key, &r.pushed, &r.pPRs, &r.state, &r.prs); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, r)
	}
	rows.Close()
	var errs []error
	for _, r := range todo {
		if r.state != r.pushed {
			if linearType[r.state] != linearType[r.pushed] || r.state == "review" {
				move := func() (string, error) { return lin.SetState(r.ext, linearType[r.state]) }
				if r.state == "review" {
					move = func() (string, error) { return lin.SetReview(r.ext) }
				}
				name, err := move()
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", r.key, err))
					continue
				}
				if name != "" {
					if _, err := b.db.Exec(`UPDATE tasks SET linear_status=?, linear_left=? WHERE id=?`, name, name, r.id); err != nil {
						errs = append(errs, err)
					}
				}
				fmt.Fprintf(log, "board: %s moved to %s\n", auto.Clean(r.key), cmp.Or(name, linearType[r.state]))
			}
			if _, err := b.db.Exec(`UPDATE task_map SET pushed_state=? WHERE source='linear' AND ext_id=?`, r.state, r.ext); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		var have, pushed []string
		_ = json.Unmarshal([]byte(r.prs), &have)
		_ = json.Unmarshal([]byte(r.pPRs), &pushed)
		for _, u := range have {
			if slices.Contains(pushed, u) {
				continue
			}
			if err := lin.AttachPR(r.ext, u); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", r.key, err))
				break
			}
			pushed = append(pushed, u)
			if _, err := b.db.Exec(`UPDATE task_map SET pushed_prs=? WHERE source='linear' AND ext_id=?`, js(pushed), r.ext); err != nil {
				errs = append(errs, err)
				break
			}
			fmt.Fprintf(log, "board: %s linked %s\n", auto.Clean(r.key), auto.Clean(u))
		}
	}
	return errors.Join(errs...)
}

// LinearSync reports whether board.linear_sync is on.
func LinearSync() bool { return config.Get("board.linear_sync", "false") == "true" }

// Source is the `board` source of smithy auto.
type Source struct {
	b     *Board
	lin   *linear.Source
	set   auto.Settings
	moved string
}

// shared is the store the board source keeps open for the process: smithy auto serve builds
// its sources every cycle, so opening one per cycle would leak handles.
var shared struct {
	sync.Mutex
	path string
	st   *store.Store
}

func sharedStore() (*store.Store, error) {
	shared.Lock()
	defer shared.Unlock()
	p := store.DefaultPath()
	if shared.st != nil && shared.path == p {
		return shared.st, nil
	}
	st, err := store.Open(p)
	if err != nil {
		return nil, err
	}
	if shared.st != nil {
		shared.st.Close()
	}
	shared.path, shared.st = p, st
	return st, nil
}

// RegisterSource adds the board to auto's issue sources.
func RegisterSource() {
	auto.Sources["board"] = func(s auto.Settings) (auto.Source, error) {
		st, err := sharedStore()
		if err != nil {
			return nil, err
		}
		src := &Source{b: New(st), set: s}
		if LinearSync() {
			if src.lin, err = linear.Open(s); err != nil {
				return nil, err
			}
		}
		return src, nil
	}
}

// Name is "board".
func (*Source) Name() string { return "board" }

// status is the name auto.statuses and auto.spec_statuses match: the Linear status while syncing,
// and, with the spec step on, a local task's own; "" for a Linear task with the sync off, whose
// status may be old.
func (s *Source) status(t Task) string {
	if s.lin != nil && s.set.ByStatus() && t.LinearID != "" || t.LinearID == "" && len(s.set.SpecStatuses) > 0 {
		return t.LinearStatus
	}
	return ""
}

// Poll syncs with Linear when board.linear_sync is on (a failed sync is a warning: the local
// board still works), then returns every ready task not held by IntakeLabel; since is ignored because a task becomes
// ready when another one closes, and the watcher dedupes by key. A task in auto.spec_statuses is
// offered in any state but in_progress: a spec changes no code. With auto.statuses or
// auto.spec_statuses set, a task with a status not offered comes back as Watch so auto sees it leave.
func (s *Source) Poll(time.Time) ([]auto.Issue, error) {
	if s.lin != nil {
		if err := s.b.Sync(s.lin, io.Discard); err != nil {
			fmt.Fprintf(os.Stderr, "board: linear sync: %s\n", auto.Clean(err.Error()))
		}
	}
	state := "todo"
	if s.set.ByStatus() {
		state = ""
	}
	ts, err := s.b.List(state)
	if err != nil {
		return nil, err
	}
	var out []auto.Issue
	for _, t := range ts {
		status, offer := s.status(t), false
		// A local idea is released by its status or by removing the label, a synced one as in Linear.
		held := auto.HasIntake(t.Labels) && !s.set.Wanted(status)
		if held && s.lin != nil && t.LinearID != "" {
			held = s.set.Held(t.Labels, t.LinearStatus)
		}
		if !held {
			ok, err := s.b.ready(t)
			if !ok && err == nil && len(t.BlockedBy) > 0 && auto.InIdea("board", strconv.FormatInt(t.ID, 10)) {
				free := t
				free.BlockedBy = nil // smithy auto holds the tasks of an idea until their blockers are merged
				ok, err = s.b.ready(free)
			}
			offer = ok && err == nil || s.set.InSpec(status) && t.State != "in_progress"
		}
		if !offer && status == "" && !(s.lin != nil && s.set.ByStatus() && t.LinearID != "") {
			continue
		}
		i := s.issue(t)
		i.Watch = !offer
		out = append(out, i)
	}
	return out, nil
}

// Links gives the state and blockers of board tasks, and of Linear issues while syncing (auto.Linker).
func (s *Source) Links(tracker string, keys []string) (map[string]auto.Link, error) {
	if tracker != s.Name() {
		if s.lin == nil {
			return nil, nil
		}
		return s.lin.Links(tracker, keys)
	}
	state := func(t Task) string { return map[string]string{"done": "completed", "canceled": "canceled"}[t.State] }
	out := map[string]auto.Link{}
	for _, k := range keys {
		n, err := ParseID(k)
		if err != nil {
			continue
		}
		t, err := s.b.Get(n)
		if err != nil {
			continue
		}
		l := auto.Link{State: state(t)}
		for _, id := range t.BlockedBy {
			if b, err := s.b.Get(id); err == nil { // a deleted blocker blocks nothing
				l.After = append(l.After, auto.Blocker{Key: strconv.FormatInt(id, 10), ID: fmt.Sprintf("B-%d", id), State: state(b)})
			}
		}
		out[k] = l
	}
	return out, nil
}

func (s *Source) issue(t Task) auto.Issue {
	i := auto.Issue{Source: "board", Key: strconv.FormatInt(t.ID, 10), ID: fmt.Sprintf("B-%d", t.ID), Title: t.Title, Body: t.Body, Labels: t.Labels, Status: s.status(t)}
	if t.LinearKey != "" {
		i.URL = "linear:" + t.LinearKey
	}
	return i
}

// Read returns the task as it stands now (auto.Specer); Linear holds the text and status of a synced one.
func (s *Source) Read(key string) (auto.Issue, error) {
	n, err := ParseID(key)
	if err != nil {
		return auto.Issue{}, err
	}
	t, err := s.b.Get(n)
	if err != nil || t.LinearID == "" {
		return s.issue(t), err
	}
	if s.lin == nil {
		return auto.Issue{}, fmt.Errorf("board: %s is a Linear task and board.linear_sync is off", t.LinearKey)
	}
	l, err := s.lin.Read(t.LinearID)
	i := s.issue(t)
	i.Title, i.Body, i.Status, i.URL = l.Title, l.Body, l.Status, l.URL
	return i, err
}

// Write sets the task's body and, when given, its status (auto.Specer): in Linear for a synced task,
// and the next sync brings it here.
func (s *Source) Write(was auto.Issue, body, status string) error {
	n, err := ParseID(was.Key)
	if err != nil {
		return err
	}
	t, err := s.b.Get(n)
	if err != nil {
		return err
	}
	if t.LinearID != "" {
		if s.lin == nil {
			return fmt.Errorf("board: %s is a Linear task and board.linear_sync is off", t.LinearKey)
		}
		was.Key, was.ID = t.LinearID, t.LinearKey
		return s.lin.Write(was, body, status)
	}
	if status == "" {
		status = was.Status
	}
	res, err := s.b.db.Exec(`UPDATE tasks SET body=?, linear_status=?, updated_at=? WHERE id=? AND body=? AND linear_status=?`,
		body, status, stamp(clock()), n, was.Body, was.Status)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return auto.ErrChanged
	}
	return nil
}

// ParseID accepts 12 or B-12.
func ParseID(s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "B-"), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("board: %q is not a task id (12 or B-12)", s)
	}
	return n, nil
}

// Report maps auto's states onto the board: started is in_progress, blocked is blocked,
// ready is review (its PR waits to be merged) and completed is done. All but blocked
// clear a local task's status, as Linear moves its card on, so approving it again shows.
func (s *Source) Report(id, state, pr string) error {
	s.moved = ""
	n, err := ParseID(id)
	if err != nil {
		return err
	}
	f := map[string]string{}
	switch state {
	case "started":
		f["state"] = "in_progress"
	case "blocked":
		f["state"] = "blocked"
	case "completed":
		f["state"] = "done"
	case "ready":
		f["state"] = "review"
	default:
		return fmt.Errorf("board: unknown report state %q", state)
	}
	if pr != "" {
		f["pr"] = pr
	}
	t, err := s.b.Get(n)
	if err != nil {
		return err
	}
	local := t.LinearID == "" && t.LinearStatus != "" && state != "blocked"
	if local {
		f["status"] = ""
	}
	if err := s.b.Set(n, f); err != nil {
		return err
	}
	if local || s.lin != nil && t.LinearID != "" {
		s.moved = f["state"]
	}
	return nil
}

// Moved is the board state the last Report gave a task with a status; the next sync takes a synced
// one's Linear issue out of auto.statuses with it (auto.Mover).
func (s *Source) Moved() string { return s.moved }
