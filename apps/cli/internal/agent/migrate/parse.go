package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the one SQLite driver smithy links (ADR 0009)
)

// record is what one transcript line gives: a message, or the session's id and folder.
type record struct {
	msg     Message
	dir, id string
}

// blocks reads a message content that is a string or a list of {type, text} blocks.
func blocks(raw json.RawMessage, textTypes ...string) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var bs []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &bs) != nil {
		return ""
	}
	var out []string
	for _, b := range bs {
		for _, t := range textTypes {
			if b.Type == t && b.Text != "" {
				out = append(out, b.Text)
			}
		}
	}
	return strings.Join(out, "\n")
}

// injected is text a harness adds around the user's own words (system reminders, environment
// blocks, slash command echoes): it is not a request.
func injected(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || strings.HasPrefix(s, "<") || strings.HasPrefix(s, "# AGENTS.md instructions") || strings.HasPrefix(s, "Caveat:")
}

func parseLine(h string, line []byte) (record, bool) {
	switch h {
	case Claude:
		return parseClaude(line)
	case Codex:
		return parseCodex(line)
	}
	return record{}, false
}

func parseClaude(line []byte) (record, bool) {
	var l struct {
		Type      string `json:"type"`
		Cwd       string `json:"cwd"`
		Sidechain bool   `json:"isSidechain"`
		Meta      bool   `json:"isMeta"`
		Message   struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Sidechain {
		return record{}, false
	}
	rec := record{dir: l.Cwd}
	if l.Meta || (l.Type != "user" && l.Type != "assistant") {
		return rec, rec.dir != ""
	}
	t := blocks(l.Message.Content, "text")
	if l.Type == "user" && injected(t) {
		return rec, rec.dir != ""
	}
	role := "agent"
	if l.Type == "user" {
		role = "user"
	}
	rec.msg = Message{role, clipBlock(t, clipText)}
	return rec, true
}

func parseCodex(line []byte) (record, bool) {
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			ID   string `json:"id"`
			Cwd  string `json:"cwd"`
			Type string `json:"type"`
			Item struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			} `json:"item"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil {
		return record{}, false
	}
	switch {
	case l.Type == "session_meta":
		return record{id: l.Payload.ID, dir: l.Payload.Cwd}, true
	case l.Type == "event_msg" && l.Payload.Type == "item_completed":
		role := ""
		switch l.Payload.Item.Type {
		case "UserMessage":
			role = "user"
		case "AgentMessage":
			role = "agent"
		default:
			return record{}, false
		}
		t := blocks(l.Payload.Item.Content, "text", "Text")
		if role == "user" && injected(t) {
			return record{}, false
		}
		return record{msg: Message{role, clipBlock(t, clipText)}}, true
	}
	return record{}, false
}

// OpenCode keeps its sessions in one SQLite file; it is opened read-only and only the session,
// message and part tables are read (never its credential tables).
func openDB(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(3000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	return db, nil
}

func listOpenCode(path string, limit int, own func(Session) bool) []Session {
	db, err := openDB(path)
	if err != nil {
		return nil
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(title,''), directory, time_updated FROM session_v2
		WHERE parent_id IS NULL AND time_archived IS NULL ORDER BY time_updated DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Session
	for len(out) < limit && rows.Next() {
		var s Session
		var ms int64
		if rows.Scan(&s.ID, &s.Title, &s.Dir, &ms) != nil || !ValidID(s.ID) || own(s) {
			continue
		}
		s.Harness, s.Updated = OpenCode, time.UnixMilli(ms)
		s.Title = clip(s.Title, titleMax)
		if s.Title == "" {
			s.Title = "(untitled)"
		}
		s.Resume = resumeCmd(OpenCode, s.ID)
		out = append(out, s)
	}
	return out
}

func findOpenCode(path, id string) (Session, error) {
	db, err := openDB(path)
	if err != nil {
		return Session{}, ErrNotFound
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s := Session{Harness: OpenCode, ID: id}
	var ms int64
	err = db.QueryRowContext(ctx, `SELECT COALESCE(title,''), directory, time_updated FROM session_v2 WHERE id = ?`, id).Scan(&s.Title, &s.Dir, &ms)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return Session{}, ErrNotFound
	}
	s.Updated = time.UnixMilli(ms)
	s.Title = clip(s.Title, titleMax)
	s.Resume = resumeCmd(OpenCode, id)
	return s, nil
}

func digestOpenCode(path, id string) (Digest, error) {
	db, err := openDB(path)
	if err != nil {
		return Digest{}, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT m.type, COALESCE(json_extract(m.data,'$.text'),''), COALESCE(p.data,'')
		FROM session_message m LEFT JOIN session_part p ON p.message_id = m.id AND p.type = 'text'
		WHERE m.session_id = ? AND m.type IN ('user','assistant') ORDER BY m.seq, p.ordinal`, id)
	if err != nil {
		return Digest{}, err
	}
	defer rows.Close()
	var d Digest
	var tail []Message
	add := func(role, t string) {
		t = clipBlock(t, clipText)
		if t == "" {
			return
		}
		m := Message{role, t}
		d.Total++
		if d.First.Text == "" && role == "user" {
			d.First = m
		}
		tail = append(tail, m)
		if len(tail) > tailBuffer {
			tail = tail[len(tail)-tailKeep:]
		}
	}
	for rows.Next() {
		var typ, utext, part string
		if err := rows.Scan(&typ, &utext, &part); err != nil {
			return Digest{}, err
		}
		if typ == "user" {
			if !injected(utext) {
				add("user", utext)
			}
			continue
		}
		var p struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(part), &p) == nil {
			add("agent", p.Text)
		}
	}
	if len(tail) > tailKeep {
		tail = tail[len(tail)-tailKeep:]
	}
	d.Tail = tail
	return d, rows.Err()
}
