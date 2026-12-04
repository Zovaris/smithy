package api

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// FileEntry is one child of a listed folder.
type FileEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir,omitempty"`
	Link bool   `json:"link,omitempty"`
	Size int64  `json:"size,omitempty"`
}

// FileList is GET /v1/sessions/{id}/files?path=: one level of a folder, folders first.
type FileList struct {
	Path      string      `json:"path"`
	Entries   []FileEntry `json:"entries"`
	Truncated bool        `json:"truncated,omitempty"`
}

// FileWindow is GET /v1/sessions/{id}/file?path=&offset=&limit=&hl=1: lines [offset,
// offset+limit) of a text file, with highlighted spans when hl is set and the language is known.
type FileWindow struct {
	Path   string        `json:"path"`
	Offset int           `json:"offset"`
	Total  int           `json:"total"`
	Size   int64         `json:"size"`
	Lines  []string      `json:"lines"`
	Spans  [][][2]string `json:"spans,omitempty"`
	Binary bool          `json:"binary,omitempty"`
	TooBig bool          `json:"too_big,omitempty"`
	Hidden bool          `json:"hidden,omitempty"`
	Notice string        `json:"notice,omitempty"`
}

// FileMarks is GET /v1/sessions/{id}/files/marks: each changed path (relative to the session
// folder) and its mark: M modified, A added, D deleted, U untracked, R renamed.
type FileMarks struct {
	Marks map[string]string `json:"marks"`
}

// FileDiff is GET /v1/sessions/{id}/files/diff?path=: the file's unified diff against HEAD.
type FileDiff struct {
	Path      string `json:"path"`
	Diff      string `json:"diff"`
	Truncated bool   `json:"truncated,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	Notice    string `json:"notice,omitempty"`
}

// FileFind is GET /v1/sessions/{id}/files/find?q=: the best fuzzy path matches.
type FileFind struct {
	Paths []string `json:"paths"`
}

// FileHit is one line matching a folder search.
type FileHit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// FileSearch is GET /v1/sessions/{id}/files/search?q=: the lines holding q across the session
// folder (case-insensitive unless q has a capital), sensitive files left out (Hidden counts them).
type FileSearch struct {
	Hits      []FileHit `json:"hits"`
	Truncated bool      `json:"truncated,omitempty"`
	Hidden    int       `json:"hidden,omitempty"`
	Engine    string    `json:"engine,omitempty"`
	Notice    string    `json:"notice,omitempty"` // why the search stopped short (timed out, failed)
}

// Folder is the session id that makes the files and PR calls read dir itself, for a client with
// no session yet: the daemon serves it as /v1/sessions/-/...?dir=.
func Folder(dir string) string { return "-" + dir }

func filesPath(session, sub string, q url.Values) string {
	if d, ok := strings.CutPrefix(session, "-"); ok {
		q.Set("dir", d)
		session = "-"
	}
	return "/v1/sessions/" + url.PathEscape(session) + "/" + sub + "?" + q.Encode()
}

// Files is GET /v1/sessions/{id}/files: one level of the folder at p ("" is the session folder).
func (c *Client) Files(ctx context.Context, session, p string) (FileList, error) {
	var out FileList
	err := c.call(ctx, "GET", filesPath(session, "files", url.Values{"path": {p}}), nil, &out)
	return out, err
}

// File is GET /v1/sessions/{id}/file: limit lines of p from offset, highlighted when hl.
func (c *Client) File(ctx context.Context, session, p string, offset, limit int, hl bool) (FileWindow, error) {
	q := url.Values{"path": {p}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if hl {
		q.Set("hl", "1")
	}
	var out FileWindow
	err := c.call(ctx, "GET", filesPath(session, "file", q), nil, &out)
	return out, err
}

// FileMarks is GET /v1/sessions/{id}/files/marks: the changed paths and their marks.
func (c *Client) FileMarks(ctx context.Context, session string) (FileMarks, error) {
	var out FileMarks
	err := c.call(ctx, "GET", filesPath(session, "files/marks", url.Values{}), nil, &out)
	return out, err
}

// FileDiff is GET /v1/sessions/{id}/files/diff: p's unified diff against HEAD.
func (c *Client) FileDiff(ctx context.Context, session, p string) (FileDiff, error) {
	var out FileDiff
	err := c.call(ctx, "GET", filesPath(session, "files/diff", url.Values{"path": {p}}), nil, &out)
	return out, err
}

// FindFiles is GET /v1/sessions/{id}/files/find: the best fuzzy matches for q.
func (c *Client) FindFiles(ctx context.Context, session, q string) (FileFind, error) {
	var out FileFind
	err := c.call(ctx, "GET", filesPath(session, "files/find", url.Values{"q": {q}}), nil, &out)
	return out, err
}

// SearchFiles is GET /v1/sessions/{id}/files/search: the lines holding q in the session folder.
func (c *Client) SearchFiles(ctx context.Context, session, q string) (FileSearch, error) {
	var out FileSearch
	err := c.call(ctx, "GET", filesPath(session, "files/search", url.Values{"q": {q}}), nil, &out)
	return out, err
}
