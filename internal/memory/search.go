//go:build harness

package memory

import (
	"database/sql"
	"regexp"
	"strings"
)

// Query is one search: free text, the project to include besides the user scope ("" for every
// project) and how many hits to return.
type Query struct {
	Text, Project, Scope string
	Limit                int
	NoUse                bool // don't count the hits as used (the UI's search)
}

// Retriever ranks active memory ids for a query. FTS is the one shipped; an embedding
// retriever (TK-116) can replace or fuse with it without a schema change (the embedding column).
type Retriever interface {
	Search(q Query) ([]int64, error)
}

// FTS is BM25 over the memories_fts index (porter stemming), body weighted over tags and
// topic_key. The query's words are OR-ed, so any shared word is a candidate and BM25 ranks.
type FTS struct{ DB *sql.DB }

var word = regexp.MustCompile(`[\p{L}\p{N}_]+`)

// stop are words too common to help a match; a query of only these searches them anyway.
var stop = map[string]bool{"a": true, "an": true, "the": true, "and": true, "or": true, "of": true, "to": true,
	"in": true, "on": true, "for": true, "is": true, "are": true, "be": true, "do": true, "does": true, "i": true,
	"we": true, "you": true, "it": true, "what": true, "which": true, "how": true, "should": true, "my": true,
	"our": true, "this": true, "that": true, "with": true, "use": true, "can": true, "me": true, "about": true}

// Match turns free text into an FTS5 MATCH expression: each word quoted (so FTS syntax in the
// text is inert) with a prefix star, OR-ed. "" when the text has no words.
func Match(text string) string {
	var all, kept []string
	seen := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(text), -1) {
		if seen[w] || len(all) >= 32 {
			continue
		}
		seen[w] = true
		t := `"` + w + `"*`
		all = append(all, t)
		if !stop[w] {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		kept = all
	}
	return strings.Join(kept, " OR ")
}

// Search implements Retriever.
func (f FTS) Search(q Query) ([]int64, error) {
	m := Match(q.Text)
	if m == "" {
		return nil, nil
	}
	sqlq := `SELECT m.id FROM memories_fts JOIN memories m ON m.id = memories_fts.rowid
		WHERE memories_fts MATCH ? AND m.status = 'active'`
	args := []any{m}
	if q.Scope != "" {
		sqlq += ` AND m.scope = ?`
		args = append(args, q.Scope)
	}
	if q.Project != "" {
		sqlq += ` AND (m.scope = 'user' OR m.project = ?)`
		args = append(args, q.Project)
	}
	sqlq += ` ORDER BY bm25(memories_fts, 1.0, 0.8, 0.6), m.use_count DESC LIMIT ?`
	args = append(args, q.Limit)
	rows, err := f.DB.Query(sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
