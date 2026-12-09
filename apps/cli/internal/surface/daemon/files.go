package daemon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mdrender"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/search"
)

// The file explorer reads a session's folder and never writes it: every route is a GET, files
// are opened through os.Root (no "..", no absolute path, no symlink out of the folder), and git
// runs only status, diff and ls-files.

var (
	// MaxFileBytes is the largest file the explorer shows; larger ones get a notice.
	MaxFileBytes int64 = 64 << 20
	// MaxDirEntries caps one folder's listing.
	MaxDirEntries = 10_000
)

const (
	fileLimit    = 200
	fileLimitMax = 2000
	lineMax      = 4096
	findMax      = 50
	findFiles    = 200_000
)

func (sv *Server) filesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/sessions/{id}/files", sv.listFiles)
	mux.HandleFunc("POST /v1/folders", sv.registerFolder)
	mux.HandleFunc("GET /v1/sessions/{id}/file", sv.readFile)
	mux.HandleFunc("GET /v1/sessions/{id}/files/marks", sv.fileMarks)
	mux.HandleFunc("GET /v1/sessions/{id}/files/diff", sv.fileDiff)
	mux.HandleFunc("GET /v1/sessions/{id}/files/find", sv.findFiles)
	mux.HandleFunc("GET /v1/sessions/{id}/files/search", sv.searchFiles)
}

// errUnknownFolder refuses a ?dir= the daemon does not know (403).
var errUnknownFolder = errors.New("this folder is not a session's folder or a known project (open a session there, or add it as a project)")

// sessionDir is the folder a files, PR or commits request reads: the session's, or for the id "-"
// (no session yet) the client's folder in ?dir=. That folder must be a clean absolute path to an
// existing directory that is, after symlinks, a session's folder, a saved project, a folder this
// machine's TUI registered (POST /v1/folders), or inside one of them; any other is errUnknownFolder.
func (sv *Server) sessionDir(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if id == "-" {
		d, ok := folderDir(r.URL.Query().Get("dir"))
		if !ok || !sv.knownFolder(d) {
			return "", errUnknownFolder
		}
		return d, nil
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return "", errNoSession
	}
	return l.s.Dir, nil
}

// knownFolder reports whether real (symlinks resolved) is a known folder or inside one.
func (sv *Server) knownFolder(real string) bool {
	var roots []string
	sv.mu.Lock()
	for _, l := range sv.sessions {
		roots = append(roots, l.s.Dir)
	}
	for d := range sv.folders {
		roots = append(roots, d)
	}
	sv.mu.Unlock()
	for _, p := range Projects().Projects {
		roots = append(roots, p.Dir)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		if rr, err := filepath.EvalSymlinks(root); err == nil {
			root = rr
		}
		if rel, err := filepath.Rel(root, real); err == nil && (rel == "." || filepath.IsLocal(rel)) {
			return true
		}
	}
	return false
}

// fromThisMachine reports a request from this machine: a loopback Host (not a tailnet name a proxy
// forwards) over a loopback or Unix socket connection.
func fromThisMachine(r *http.Request) bool {
	if loopback, _ := hostKind(r); !loopback {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr == "" || r.RemoteAddr == "@"
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// registerFolder is POST /v1/folders {"dir"}: a TUI on this machine names the folder it runs in,
// so /files, /pr and /commits can read it before any session starts. Remote clients get 403.
// The set lives in memory and is logged.
func (sv *Server) registerFolder(w http.ResponseWriter, r *http.Request) {
	if !fromThisMachine(r) {
		writeJSON(w, 403, map[string]string{"error": "only a client on this machine can register its folder"})
		return
	}
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "want {\"dir\": \"/abs/path\"}"})
		return
	}
	d, ok := folderDir(req.Dir)
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "dir must be a clean absolute path to a folder other than /"})
		return
	}
	sv.mu.Lock()
	if sv.folders == nil {
		sv.folders = map[string]bool{}
	}
	sv.folders[d] = true
	sv.mu.Unlock()
	unhide(ProjectRoot(d))
	log.Printf("smithy daemon: registered folder %s for a local client", d)
	writeJSON(w, 200, map[string]string{"dir": d})
}

func folderDir(d string) (string, bool) {
	if d == "" || !filepath.IsAbs(d) || filepath.Clean(d) != d || filepath.Dir(d) == d {
		return "", false
	}
	real, err := filepath.EvalSymlinks(d)
	if err != nil {
		return "", false
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return "", false
	}
	return real, true
}

var errBadPath = errors.New("path is outside the session folder")

// localPath is the slash path p as a path inside the folder ("." for the folder), or errBadPath.
func localPath(p string) (string, error) {
	if p == "" || p == "." || p == "/" {
		return ".", nil
	}
	p = filepath.FromSlash(p)
	if strings.ContainsRune(p, 0) || !filepath.IsLocal(p) {
		return "", errBadPath
	}
	return filepath.Clean(p), nil
}

// openRoot is the session's folder as an os.Root and the request's path inside it; it answers
// the request itself (404 or 400) and returns ok false on failure.
func (sv *Server) openRoot(w http.ResponseWriter, r *http.Request) (*os.Root, string, string, bool) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return nil, "", "", false
	}
	rel, err := localPath(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return nil, "", "", false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "session folder is gone"})
		return nil, "", "", false
	}
	return root, dir, rel, true
}

// pathErr answers a failed open or stat inside the root: 404 when missing, else 400 (escapes).
func pathErr(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(w, 404, map[string]string{"error": "no such file"})
		return
	}
	writeJSON(w, 400, map[string]string{"error": errBadPath.Error()})
}

// hiddenNotice replaces a sensitive file's content and diff unless files.show_sensitive is true.
const hiddenNotice = "This file may hold secrets, so its content is hidden. Set files.show_sensitive to true (Settings) to show it."

// secretScan is how much of a file the secret scanner reads to decide it is sensitive.
const secretScan = 1 << 20

func showSensitive() bool { return config.Get("files.show_sensitive", "false") == "true" }

// sensitiveName reports whether a file's name marks it as holding secrets: .env*, *.pem, *.key,
// id_* (ssh keys), and credential files.
func sensitiveName(p string) bool {
	b := strings.ToLower(path.Base(filepath.ToSlash(p)))
	switch b {
	case "credentials", "credentials.json", ".netrc", "_netrc", ".git-credentials", ".npmrc", ".pypirc", ".htpasswd", "auth.json", "daemon.token":
		return true
	}
	if strings.HasPrefix(b, ".env") || strings.HasPrefix(b, "id_") {
		return true
	}
	switch path.Ext(b) {
	case ".pem", ".key", ".p12", ".pfx", ".jks", ".keystore":
		return true
	}
	return false
}

// sensitive reports whether rel (opened as f) should be hidden: by name, or when the secret
// scanner flags its first MB.
func sensitive(rel string, head []byte) bool {
	return sensitiveName(rel) || proof.Secret(string(head)) != ""
}

func (sv *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	root, _, rel, ok := sv.openRoot(w, r)
	if !ok {
		return
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		pathErr(w, err)
		return
	}
	defer f.Close()
	des, err := f.ReadDir(MaxDirEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]string{"error": "not a folder"})
		return
	}
	out := FileList{Path: filepath.ToSlash(rel), Entries: []FileEntry{}}
	for _, de := range des {
		if de.Name() == ".git" && rel == "." {
			continue
		}
		if len(out.Entries) == MaxDirEntries {
			out.Truncated = true
			break
		}
		e := FileEntry{Name: de.Name(), Dir: de.IsDir(), Link: de.Type()&fs.ModeSymlink != 0}
		if e.Link {
			if fi, err := root.Stat(filepath.Join(rel, de.Name())); err == nil {
				e.Dir = fi.IsDir()
			}
		}
		if !e.Dir {
			if fi, err := de.Info(); err == nil {
				e.Size = fi.Size()
			}
		}
		out.Entries = append(out.Entries, e)
	}
	slices.SortFunc(out.Entries, func(a, b FileEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	writeJSON(w, 200, out)
}

func queryInt(r *http.Request, k string, def, lo, hi int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(k))
	if err != nil {
		return def
	}
	return min(max(n, lo), hi)
}

func (sv *Server) readFile(w http.ResponseWriter, r *http.Request) {
	root, _, rel, ok := sv.openRoot(w, r)
	if !ok {
		return
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		pathErr(w, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		writeJSON(w, 400, map[string]string{"error": "not a file"})
		return
	}
	offset := queryInt(r, "offset", 0, 0, 1<<31-1)
	limit := queryInt(r, "limit", fileLimit, 1, fileLimitMax)
	out := FileWindow{Path: filepath.ToSlash(rel), Offset: offset, Size: fi.Size(), Lines: []string{}}
	if fi.Size() > MaxFileBytes {
		out.TooBig, out.Notice = true, "This file is over "+strconv.FormatInt(MaxFileBytes>>20, 10)+" MB, so it is not shown."
		writeJSON(w, 200, out)
		return
	}
	br := bufio.NewReaderSize(f, 64<<10)
	if head, _ := br.Peek(8000); bytes.IndexByte(head, 0) >= 0 {
		out.Binary, out.Notice = true, "This is a binary file, so it is not shown."
		writeJSON(w, 200, out)
		return
	}
	if !showSensitive() {
		head, _ := br.Peek(secretScan)
		if sensitive(rel, head) {
			out.Hidden, out.Notice = true, hiddenNotice
			writeJSON(w, 200, out)
			return
		}
	}
	out.Lines, out.Total = window(br, offset, limit)
	if !showSensitive() && proof.Secret(strings.Join(out.Lines, "\n")) != "" {
		out.Lines, out.Total, out.Hidden, out.Notice = []string{}, 0, true, hiddenNotice
		writeJSON(w, 200, out)
		return
	}
	if r.URL.Query().Get("hl") == "1" && len(out.Lines) > 0 {
		if spans, err := mdrender.Highlight(mdrender.BinDir(), rel, strings.Join(out.Lines, "\n")); err == nil && len(spans) >= len(out.Lines) {
			for _, l := range spans[:len(out.Lines)] {
				line := make([][2]string, len(l))
				for i, sp := range l {
					line[i] = sp
				}
				out.Spans = append(out.Spans, line)
			}
		}
	}
	writeJSON(w, 200, out)
}

// window reads lines [offset, offset+limit) of r and counts every line, reading the rest without
// keeping it, so a long file costs one pass of newline counting.
func window(r *bufio.Reader, offset, limit int) ([]string, int) {
	lines := []string{}
	n := 0
	var cur []byte
	partial := false
	for {
		chunk, err := r.ReadSlice('\n')
		if len(chunk) > 0 {
			partial = true
			if n >= offset && n < offset+limit && len(cur) < lineMax {
				cur = append(cur, chunk[:min(len(chunk), lineMax-len(cur))]...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == nil {
			if n >= offset && n < offset+limit {
				lines = append(lines, strings.TrimRight(string(cur), "\r\n"))
			}
			cur, partial = cur[:0], false
			n++
			if n >= offset+limit {
				return lines, n + countLines(r)
			}
			continue
		}
		if partial {
			if n >= offset && n < offset+limit {
				lines = append(lines, strings.TrimRight(string(cur), "\r\n"))
			}
			n++
		}
		return lines, n
	}
}

// countLines counts the lines left in r (a last line without a newline counts).
func countLines(r io.Reader) int {
	buf := make([]byte, 64<<10)
	n, last := 0, byte('\n')
	for {
		k, err := r.Read(buf)
		if k > 0 {
			n += bytes.Count(buf[:k], []byte{'\n'})
			last = buf[k-1]
		}
		if err != nil {
			break
		}
	}
	if last != '\n' {
		n++
	}
	return n
}

// gitOut runs a read-only git command in dir, keeping at most MaxDiff bytes.
func gitOut(dir string, args ...string) (string, bool, error) {
	return gitOutCtx(context.Background(), dir, args...)
}

// gitTimeout caps one read-only git run; a var so tests can shorten it.
var gitTimeout = 20 * time.Second

// gitOutCtx is gitOut stopped when ctx ends (a request the client gave up on) or after
// gitTimeout.
func gitOutCtx(ctx context.Context, dir string, args ...string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-c", "core.quotepath=off"}, args...)...) // #nosec G204 -- fixed git subcommands; paths go after -- as :(literal) pathspecs
	c.Dir = dir
	var out capped
	out.n = MaxDiff + 1
	c.Stdout = &out
	err := c.Run()
	s := out.b.String()
	return clipBytes(s, MaxDiff), len(s) > MaxDiff, err
}

func (sv *Server) fileMarks(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	writeJSON(w, 200, FileMarks{Marks: gitMarks(dir)})
}

// gitMarks reads git status for dir; paths are relative to dir and outside ones are dropped.
func gitMarks(dir string) map[string]string {
	marks := map[string]string{}
	prefix, _, err := gitOut(dir, "rev-parse", "--show-prefix")
	if err != nil {
		return marks
	}
	prefix = strings.TrimSpace(prefix)
	st, _, err := gitOut(dir, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", ".")
	if err != nil {
		return marks
	}
	recs := strings.Split(st, "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if len(rec) < 4 {
			continue
		}
		x, y, p := rec[0], rec[1], rec[3:]
		mark := "M"
		switch {
		case x == '?' && y == '?':
			mark = "U"
		case x == 'R' || y == 'R' || x == 'C':
			mark = "R"
			i++
		case x == 'A':
			mark = "A"
		case x == 'D' || y == 'D':
			mark = "D"
		}
		if rel, ok := strings.CutPrefix(p, prefix); ok {
			marks[rel] = mark
		}
	}
	return marks
}

func (sv *Server) fileDiff(w http.ResponseWriter, r *http.Request) {
	root, dir, rel, ok := sv.openRoot(w, r)
	if !ok {
		return
	}
	defer root.Close()
	if rel == "." {
		writeJSON(w, 400, map[string]string{"error": "name a file"})
		return
	}
	if _, err := root.Lstat(filepath.Dir(rel)); err != nil {
		pathErr(w, err)
		return
	}
	fi, err := root.Stat(rel)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		pathErr(w, err)
		return
	case err == nil && fi.IsDir():
		writeJSON(w, 400, map[string]string{"error": "not a file"})
		return
	}
	slash := filepath.ToSlash(rel)
	out := FileDiff{Path: slash}
	if !showSensitive() {
		var head []byte
		if f, err := root.Open(rel); err == nil {
			head, _ = io.ReadAll(io.LimitReader(f, secretScan))
			f.Close()
		}
		if sensitive(rel, head) {
			out.Hidden, out.Notice = true, hiddenNotice
			writeJSON(w, 200, out)
			return
		}
	}
	out.Diff, out.Truncated, _ = gitOut(dir, "diff", "HEAD", "--no-color", "--no-ext-diff", "--", ":(literal)"+slash)
	if out.Diff == "" && err == nil {
		if m := gitMarks(dir)[slash]; m == "U" {
			out.Diff, out.Truncated, _ = gitOut(dir, "diff", "--no-index", "--no-color", "--no-ext-diff", "--", os.DevNull, slash)
		}
	}
	if !showSensitive() && proof.Secret(out.Diff) != "" {
		out.Diff, out.Truncated, out.Hidden, out.Notice = "", false, true, hiddenNotice
	}
	writeJSON(w, 200, out)
}

type fileIndex struct {
	at    time.Time
	paths []string
}

var (
	findMu    sync.Mutex
	findCache = map[string]fileIndex{}
)

// allFiles is dir's files (git's tracked and untracked-not-ignored, else a walk), cached briefly
// so typing in the jump box does not list the tree on every key.
func allFiles(dir string) []string {
	findMu.Lock()
	c, ok := findCache[dir]
	findMu.Unlock()
	if ok && time.Since(c.at) < 10*time.Second {
		return c.paths
	}
	var paths []string
	if out, _, err := gitOut(dir, "ls-files", "-co", "--exclude-standard", "-z"); err == nil {
		for p := range strings.SplitSeq(out, "\x00") {
			if p != "" {
				paths = append(paths, p)
			}
		}
	} else {
		root, err := os.OpenRoot(dir)
		if err == nil {
			_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
				switch {
				case err != nil:
					return nil
				case d.IsDir() && d.Name() == ".git":
					return fs.SkipDir
				case len(paths) >= findFiles:
					return fs.SkipAll
				case !d.IsDir():
					paths = append(paths, p)
				}
				return nil
			})
			root.Close()
		}
	}
	findMu.Lock()
	findCache[dir] = fileIndex{at: time.Now(), paths: paths}
	findMu.Unlock()
	return paths
}

// fuzzy scores p for q (letters in order, case-insensitive); higher is better, -1 is no match.
// Matches in the base name, at word starts and in a row score more; shorter paths win ties.
func fuzzy(p, q string) int {
	lp := strings.ToLower(p)
	base := len(lp) - len(path.Base(lp))
	score, j, run := 0, 0, 0
	for i := 0; i < len(lp) && j < len(q); i++ {
		if lp[i] != q[j] {
			run = 0
			continue
		}
		s := 1 + run
		if i >= base {
			s += 2
		}
		if i == 0 || strings.ContainsRune("/._-", rune(lp[i-1])) {
			s += 3
		}
		score += s
		run++
		j++
	}
	if j < len(q) {
		return -1
	}
	return score*1000 + 999 - min(len(p), 999)
}

func (sv *Server) findFiles(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	q := strings.ToLower(strings.ReplaceAll(r.URL.Query().Get("q"), " ", ""))
	type hit struct {
		p string
		s int
	}
	var hits []hit
	for _, p := range allFiles(dir) {
		if s := fuzzy(p, q); s >= 0 {
			hits = append(hits, hit{p, s})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.s - a.s })
	out := FileFind{Paths: []string{}}
	for _, h := range hits[:min(len(hits), findMax)] {
		out.Paths = append(out.Paths, h.p)
	}
	writeJSON(w, 200, out)
}

const searchMax = 500

// searchTimeout caps one folder search; a var so tests can shorten it.
var searchTimeout = 20 * time.Second

// searchFiles finds the lines holding q across the session folder with the bundled ripgrep
// (else git ls-files or a walk): literal text, case-insensitive unless q has a capital, and
// never a sensitive file's lines unless files.show_sensitive is true.
func (sv *Server) searchFiles(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	q := r.URL.Query().Get("q")
	out := FileSearch{Hits: []FileHit{}}
	if strings.TrimSpace(q) == "" || strings.ContainsRune(q, 0) {
		writeJSON(w, 200, out)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), searchTimeout)
	defer cancel()
	res, err := search.Run(search.Options{Ctx: ctx, Root: dir, Pattern: q, Fixed: true, IgnoreCase: strings.ToLower(q) == q,
		MaxMatches: searchMax, MaxBytes: 1 << 20, Rg: search.FindRg(mdrender.BinDir())})
	if err != nil {
		out.Notice = "the search failed"
		if errors.Is(err, context.DeadlineExceeded) {
			out.Notice = "the search took over " + searchTimeout.String() + " and stopped"
		}
		writeJSON(w, 200, out)
		return
	}
	out.Engine, out.Truncated = res.Engine, res.Truncated
	show := showSensitive()
	hidden := map[string]bool{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "session folder is gone"})
		return
	}
	defer root.Close()
	for _, m := range res.Matches {
		p := strings.TrimPrefix(m.Path, "./")
		if !show {
			h, seen := hidden[p]
			if !seen {
				var head []byte
				if f, err := root.Open(filepath.FromSlash(p)); err == nil {
					head, _ = io.ReadAll(io.LimitReader(f, secretScan))
					f.Close()
				}
				h = sensitive(p, head)
				hidden[p] = h
				if h {
					out.Hidden++
				}
			}
			if h {
				continue
			}
		}
		out.Hits = append(out.Hits, FileHit{Path: p, Line: m.Line, Text: m.Text})
	}
	writeJSON(w, 200, out)
}
