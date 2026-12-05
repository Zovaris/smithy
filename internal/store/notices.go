package store

import (
	"database/sql"
	"time"
)

// MaxNotices and NoticeAge cap the inbox: the newest MaxNotices, none older than NoticeAge.
const (
	MaxNotices = 200
	NoticeAge  = 30 * 24 * time.Hour
)

// Notice is one inbox entry: a notification the daemon sent, kept so it can be read later.
// Key makes it unique; Read is per reader (a paired device, or a login).
type Notice struct {
	ID       int64     `json:"id"`
	Key      string    `json:"-"`
	Time     time.Time `json:"time"`
	Kind     string    `json:"kind"`
	Server   string    `json:"server,omitempty"`
	Session  string    `json:"session,omitempty"`
	Title    string    `json:"title"`
	Text     string    `json:"text,omitempty"`
	URL      string    `json:"url,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Answered string    `json:"answered,omitempty"`
	Read     bool      `json:"read,omitempty"`
}

const noticeCols = `id, key, time, kind, server, session, title, text, url, decision, answered`

func scanNotice(r interface{ Scan(...any) error }, extra ...any) (Notice, error) {
	var n Notice
	var ts string
	err := r.Scan(append([]any{&n.ID, &n.Key, &ts, &n.Kind, &n.Server, &n.Session, &n.Title, &n.Text, &n.URL, &n.Decision, &n.Answered}, extra...)...)
	if err == nil {
		n.Time, err = time.Parse(time.RFC3339Nano, ts)
	}
	return n, err
}

// AddNotice keeps n (a zero Time is now) and returns it with its id; a Key already kept returns
// the kept one unchanged. Notices past MaxNotices or older than NoticeAge are dropped.
func (s *Store) AddNotice(n Notice) (Notice, error) {
	if n.Time.IsZero() {
		n.Time = time.Now()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Notice{}, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`INSERT INTO notices (key, time, kind, server, session, title, text, url, decision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(key) DO NOTHING`,
		n.Key, n.Time.UTC().Format(time.RFC3339Nano), n.Kind, n.Server, n.Session, n.Title, n.Text, n.URL, n.Decision)
	if err != nil {
		return Notice{}, err
	}
	got, err := scanNotice(tx.QueryRow(`SELECT `+noticeCols+` FROM notices WHERE key = ?`, n.Key))
	if err != nil {
		return Notice{}, err
	}
	cut := time.Now().Add(-NoticeAge).UTC().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`DELETE FROM notices WHERE time < ? OR id NOT IN (SELECT id FROM notices ORDER BY id DESC LIMIT ?)`, cut, MaxNotices); err != nil {
		return Notice{}, err
	}
	return got, tx.Commit()
}

// Notices is the newest limit notices, newest first, marked Read for reader, and how many of
// all kept notices reader has not read.
func (s *Store) Notices(reader string, limit int) ([]Notice, int, error) {
	rows, err := s.db.Query(`SELECT `+noticeCols+`, EXISTS (SELECT 1 FROM notice_reads r WHERE r.reader = ? AND r.notice = notices.id) FROM notices ORDER BY id DESC LIMIT ?`, reader, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Notice{}
	for rows.Next() {
		var read bool
		n, err := scanNotice(rows, &read)
		if err != nil {
			return nil, 0, err
		}
		n.Read = read
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var unread int
	err = s.db.QueryRow(`SELECT COUNT(*) FROM notices WHERE id NOT IN (SELECT notice FROM notice_reads WHERE reader = ?)`, reader).Scan(&unread)
	return out, unread, err
}

// MarkNoticesRead marks ids read for reader; no ids marks every kept notice.
func (s *Store) MarkNoticesRead(reader string, ids []int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if len(ids) == 0 {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO notice_reads (reader, notice) SELECT ?, id FROM notices`, reader); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO notice_reads (reader, notice) SELECT ?, id FROM notices WHERE id = ?`, reader, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AnswerNotice records how notice id's decision was answered.
func (s *Store) AnswerNotice(id int64, answered string) error {
	res, err := s.db.Exec(`UPDATE notices SET answered = ? WHERE id = ?`, answered, id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return sql.ErrNoRows
	}
	return nil
}
