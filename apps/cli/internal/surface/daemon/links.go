package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	neturl "net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const (
	KindSessionLink  = "session_link"
	KindSessionLinks = "session_links"
	// KindSessionUnlink removes a link by hand; a found one (branch, mention) stays hidden.
	KindSessionUnlink = "session_unlink"
	linksMax          = 20
	linkTextMax       = 8 << 10
)

func sameLinks(a, b SessionLinks) bool {
	x, _ := json.Marshal([]any{a.PRs, a.Issues, a.URLs, a.Error})
	y, _ := json.Marshal([]any{b.PRs, b.Issues, b.URLs, b.Error})
	return string(x) == string(y)
}

// Linker keeps every session's links current: each session is polled on its own backoff
// (Base, doubled after each unchanged poll up to Max, back to Base on a change), and a change
// is pushed over the event stream as a session_links event.
type Linker struct {
	PR       func(url string) (ghx.PRLink, error)
	GHIssue  func(repo string, n int) (ghx.IssueLink, error)
	Linear   func(id string) (linear.Issue, error)
	BranchPR func(repo, branch string) (string, error)
	Branch   func(dir string) string
	Repo     func(dir string) string
	Base     time.Duration
	Max      time.Duration
	Now      func() time.Time
	// Slow, when set and true, refreshes at Max only: webhooks bring changes (TK-12).
	Slow func() bool

	run     sync.Mutex
	mu      sync.Mutex
	next    map[string]time.Time
	backoff map[string]time.Duration
	missing map[string]bool
	limited time.Time // GitHub said rate limit: no GitHub calls until then
}

// ghPause is how long links stop calling GitHub after it reports a rate limit.
const ghPause = 15 * time.Minute

// ghLimited reports whether GitHub calls are paused, and until when.
func (k *Linker) ghLimited() (time.Time, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.limited, k.now().Before(k.limited)
}

func (k *Linker) pauseGH() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.limited = k.now().Add(ghPause)
}

// rateLimited reports whether err is GitHub's rate limit.
func rateLimited(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "rate limit") || strings.Contains(m, "secondary rate")
}

// NewLinker is the daemon's linker over gh (or the token API) and the stored Linear key.
func NewLinker() *Linker {
	return &Linker{PR: ghx.LinkPR, GHIssue: ghx.LinkIssue, Linear: linear.Lookup, BranchPR: ghx.BranchPR,
		Branch: gitBranch, Base: time.Minute, Max: 10 * time.Minute}
}

func gitBranch(dir string) string {
	b, err := ghx.Git(ghx.Exec{}, dir, "branch", "--show-current")
	if err != nil {
		return ""
	}
	return b
}

func gitRepoName(dir string) string {
	b, err := ghx.Git(ghx.Exec{}, dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	r := repoOf(b)
	if _, rest, ok := strings.Cut(r, "/"); ok {
		return rest
	}
	return ""
}

func (k *Linker) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func (k *Linker) every(id string) time.Duration {
	k.mu.Lock()
	defer k.mu.Unlock()
	if d := k.backoff[id]; d > 0 {
		return d
	}
	return k.Base
}

func (k *Linker) schedule(id string, changed bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.next == nil {
		k.next, k.backoff = map[string]time.Time{}, map[string]time.Duration{}
	}
	d := k.Base
	if prev, ok := k.backoff[id]; ok && !changed {
		d = min(prev*2, k.Max)
	}
	if k.Slow != nil && k.Slow() {
		d = k.Max
	}
	k.backoff[id], k.next[id] = d, k.now().Add(d)
}

// Kick makes every session due for a refresh on the next tick (a webhook said something changed).
func (k *Linker) Kick() {
	k.mu.Lock()
	defer k.mu.Unlock()
	clear(k.next)
}

func (k *Linker) due(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	n, ok := k.next[id]
	return !ok || !k.now().Before(n)
}

func (k *Linker) isMissing(key string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.missing[key]
}

func (k *Linker) setMissing(key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.missing == nil {
		k.missing = map[string]bool{}
	}
	k.missing[key] = true
}

// Tick refreshes every session, and every pull request a question waits on, whose backoff ran out.
func (k *Linker) Tick(sv *Server) {
	for _, s := range sv.Sessions() {
		if k.due(s.ID) {
			sv.refreshLinks(s.ID)
		}
	}
	for _, pr := range sv.pullsAsked() {
		if _, paused := k.ghLimited(); paused || !k.due(pr) {
			continue
		}
		p, err := k.PR(pr)
		if err != nil && rateLimited(err) {
			k.pauseGH()
		}
		k.schedule(pr, false)
		if err == nil && (p.State == "MERGED" || p.State == "CLOSED") {
			sv.pullOver(pr, p.State)
		}
	}
}

// Run ticks every interval until ctx ends.
func (k *Linker) Run(ctx context.Context, sv *Server, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		readUntil(ctx, func() { k.Tick(sv) })
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

var (
	linearRefRe = regexp.MustCompile(`\b([A-Z][A-Z0-9]{0,9}-[0-9]{1,7})\b`)
	ghRefRe     = regexp.MustCompile(`(?:^|[^\w/&])#([0-9]{1,7})\b`)
)

// linkRefs is the Linear ids and GitHub issue numbers in a branch, explicit refs and texts,
// first seen first; teams, when set, keeps only those Linear team keys.
func linkRefs(branch string, texts, refs, teams []string) ([]string, []int) {
	var lin []string
	var gh []int
	addLin := func(s string) {
		for _, m := range linearRefRe.FindAllStringSubmatch(s, -1) {
			key, _, _ := strings.Cut(m[1], "-")
			if !slices.Contains(lin, m[1]) && (len(teams) == 0 || slices.Contains(teams, key)) {
				lin = append(lin, m[1])
			}
		}
	}
	addGH := func(s string) {
		for _, m := range ghRefRe.FindAllStringSubmatch(s, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && !slices.Contains(gh, n) {
				gh = append(gh, n)
			}
		}
	}
	addLin(strings.ToUpper(branch))
	for _, r := range refs {
		addLin(r)
		addGH(r)
	}
	for _, t := range texts {
		addLin(t)
		addGH(t)
	}
	return lin, gh
}

func linearTeams() []string {
	var out []string
	for _, t := range strings.Split(strings.ToUpper(config.Get("linear.team", "")), ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// refreshLinks reads one session's links and pushes them when they changed.
func (sv *Server) refreshLinks(id string) (SessionLinks, bool) {
	k := sv.Links
	k.run.Lock()
	defer k.run.Unlock()
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return SessionLinks{}, false
	}
	dir, prs, refs := l.s.Dir, slices.Clone(l.s.PRs), slices.Clone(l.s.Links)
	var texts []string
	for _, h := range l.history {
		if h.Role == "user" && len(texts) < 8 {
			texts = append(texts, text.Cut(h.Text, linkTextMax))
		}
		for _, u := range mentionRe.FindAllString(text.Cut(h.Text, linkTextMax), -1) {
			if !slices.Contains(refs, u) && len(refs) < 2*linksMax {
				refs = append(refs, u)
			}
		}
	}
	hidden := slices.Clone(l.hidden)
	var prev SessionLinks
	if l.links != nil {
		prev = *l.links
	}
	sv.mu.Unlock()

	out := hide(k.collect(id, dir, prs, refs, texts), hidden)
	if _, p := k.ghLimited(); p {
		out.PRs = prev.PRs
		for _, is := range prev.Issues {
			if is.Kind == "github" {
				out.Issues = append(out.Issues, is)
			}
		}
	}
	changed := !sameLinks(out, prev)
	k.schedule(id, changed)
	sv.mu.Lock()
	if changed {
		if _, err := sv.appendLocked(KindSessionLinks, id, out); err != nil {
			sv.log("links: " + err.Error())
		}
		v := out
		l.links = &v
	} else if l.links != nil {
		l.links.Checked = out.Checked
	}
	sv.mu.Unlock()
	return out, changed
}

func (k *Linker) collect(id, dir string, prs, refs, texts []string) SessionLinks {
	repo := gitRepoName
	if k.Repo != nil {
		repo = k.Repo
	}
	return k.collectIn(id, repo(dir), k.Branch(dir), prs, refs, texts)
}

func (k *Linker) collectIn(id, repo, branch string, prs, refs, texts []string) SessionLinks {
	out := SessionLinks{Session: id, PRs: []ghx.PRLink{}, Issues: []LinkIssue{}, Checked: k.now().UTC()}
	var errs []string
	note := func(err error) {
		if err != nil && rateLimited(err) {
			k.pauseGH()
			return
		}
		if err != nil && !errors.Is(err, ghx.ErrNotFound) && !errors.Is(err, linear.ErrNotFound) && !errors.Is(err, auto.ErrNoAccess) {
			if m := text.Clean(err.Error()); !slices.Contains(errs, m) {
				errs = append(errs, m)
			}
		}
	}
	urls := slices.Clone(prs)
	var issueURLs []string
	for _, r := range refs {
		switch {
		case tendPRURL(r):
			urls = append(urls, r)
		case ghIssueURLRe.MatchString(r):
			issueURLs = append(issueURLs, r)
		case linearURLRe.MatchString(r):
			refs = append(refs, strings.ToUpper(linearURLRe.FindStringSubmatch(r)[1]))
		case strings.HasPrefix(r, "http") && len(out.URLs) < linksMax:
			if u, err := neturl.Parse(r); err == nil {
				out.URLs = append(out.URLs, LinkURL{URL: r, Host: u.Host, Title: strings.TrimSuffix(u.Host+u.Path, "/")})
			}
		}
	}
	_, paused := k.ghLimited()
	if paused {
		urls, issueURLs = nil, nil
	}
	if repo != "" && branch != "" && k.BranchPR != nil && !paused {
		u, err := k.BranchPR(repo, branch)
		note(err)
		if tendPRURL(u) {
			urls = append(urls, u)
		}
	}
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[u] || len(out.PRs) >= linksMax {
			continue
		}
		seen[u] = true
		p, err := k.PR(u)
		if err != nil {
			note(err)
			continue
		}
		out.PRs = append(out.PRs, p)
		texts = append(texts, p.Title, text.Cut(p.Body, linkTextMax))
	}
	var lrefs []string
	for _, r := range refs {
		if !strings.HasPrefix(r, "http") {
			lrefs = append(lrefs, r)
		}
	}
	lin, gh := linkRefs(branch, texts, lrefs, linearTeams())
	for _, idv := range lin {
		if len(out.Issues) >= linksMax || k.isMissing("linear:"+idv) {
			continue
		}
		is, err := k.Linear(idv)
		if errors.Is(err, linear.ErrNotFound) {
			k.setMissing("linear:" + idv)
		}
		if err != nil {
			note(err)
			if errors.Is(err, auto.ErrNoAccess) {
				break
			}
			continue
		}
		out.Issues = append(out.Issues, LinkIssue{Kind: "linear", ID: is.ID, Title: is.Title, URL: is.URL, Status: is.Status, Assignee: is.Assignee, Milestone: is.Milestone})
	}
	for _, u := range issueURLs {
		m := ghIssueURLRe.FindStringSubmatch(u)
		n, _ := strconv.Atoi(m[2])
		key := "gh:" + m[1] + "#" + m[2]
		if len(out.Issues) >= linksMax || k.isMissing(key) || slices.ContainsFunc(out.Issues, func(i LinkIssue) bool { return i.URL == u }) {
			continue
		}
		is, err := k.GHIssue(m[1], n)
		if errors.Is(err, ghx.ErrNotFound) {
			k.setMissing(key)
		}
		if err != nil {
			note(err)
			continue
		}
		id := "#" + m[2]
		if m[1] != repo {
			id = m[1] + "#" + m[2]
		}
		out.Issues = append(out.Issues, LinkIssue{Kind: "github", ID: id, Title: is.Title, URL: is.URL, Status: is.State, Assignee: is.Assignee, Milestone: is.Milestone})
	}
	for _, n := range gh {
		key := "gh:" + repo + "#" + strconv.Itoa(n)
		if _, p := k.ghLimited(); p || repo == "" || len(out.Issues) >= linksMax || k.isMissing(key) || slices.ContainsFunc(out.Issues, func(i LinkIssue) bool { return i.ID == "#"+strconv.Itoa(n) }) {
			continue
		}
		is, err := k.GHIssue(repo, n)
		if errors.Is(err, ghx.ErrNotFound) {
			k.setMissing(key)
		}
		if err != nil {
			note(err)
			continue
		}
		out.Issues = append(out.Issues, LinkIssue{Kind: "github", ID: "#" + strconv.Itoa(is.Number), Title: is.Title, URL: is.URL, Status: is.State, Assignee: is.Assignee, Milestone: is.Milestone})
	}
	out.Error = strings.Join(errs, "; ")
	if until, p := k.ghLimited(); p {
		out.Error = "links paused: GitHub rate limit, retry " + until.Local().Format("15:04")
	}
	return out
}

// SessionLinksOf is the last links read for a session (replayed after a restart).
func (sv *Server) SessionLinksOf(id string) (SessionLinks, bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil || l.links == nil {
		return SessionLinks{}, false
	}
	return *l.links, true
}

func (sv *Server) getLinks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !sv.hasSession(id) {
		sessionErr(w, errNoSession)
		return
	}
	if l, ok := sv.SessionLinksOf(id); ok {
		writeJSON(w, 200, l)
		return
	}
	if sv.Links == nil {
		writeJSON(w, 200, SessionLinks{Session: id, PRs: []ghx.PRLink{}, Issues: []LinkIssue{}})
		return
	}
	l, _ := sv.refreshLinks(id)
	writeJSON(w, 200, l)
}

var ghIssueRefRe = regexp.MustCompile(`^#[0-9]{1,7}$`)

var (
	ghIssueURLRe = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/issues/([0-9]{1,7})$`)
	linearURLRe  = regexp.MustCompile(`^https://linear\.app/[A-Za-z0-9_-]+/issue/([A-Za-z][A-Za-z0-9]{0,9}-[0-9]{1,7})(?:/[A-Za-z0-9_-]*)?$`)
	// mentionRe is a PR, GitHub issue or Linear issue URL in a session's messages.
	mentionRe = regexp.MustCompile(`https://(?:github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/(?:pull|issues)/[0-9]{1,7}|linear\.app/[A-Za-z0-9_-]+/issue/[A-Za-z][A-Za-z0-9]{0,9}-[0-9]{1,7})\b`)
)

// validLinkRef is a ref /links accepts: a Linear id, #<n> or any http(s) URL.
func validLinkRef(s string) bool {
	return linear.IDRe.MatchString(s) || ghIssueRefRe.MatchString(s) || webURL(s)
}

func webURL(s string) bool {
	if len(s) > 2048 || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return false
	}
	u, err := neturl.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

// hide drops the links removed by hand: a PR or URL by its URL, an issue by its id or URL.
func hide(l SessionLinks, hidden []string) SessionLinks {
	if len(hidden) == 0 {
		return l
	}
	l.PRs = slices.DeleteFunc(l.PRs, func(p ghx.PRLink) bool { return slices.Contains(hidden, p.URL) })
	l.Issues = slices.DeleteFunc(l.Issues, func(i LinkIssue) bool { return slices.Contains(hidden, i.ID) || slices.Contains(hidden, i.URL) })
	l.URLs = slices.DeleteFunc(l.URLs, func(u LinkURL) bool { return slices.Contains(hidden, u.URL) })
	return l
}

// linkRef normalizes a typed ref: a URL as given, an id upper-cased.
func linkRef(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "http") {
		s = strings.ToUpper(s)
	}
	return s
}

func (sv *Server) addLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct{ Ref string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		http.Error(w, "body: {\"ref\": \"TK-123\" | \"#12\" | PR URL}", 400)
		return
	}
	ref := linkRef(in.Ref)
	if !validLinkRef(ref) {
		http.Error(w, "ref must be a Linear id (TK-123), a GitHub issue (#12) or an http(s) URL", 400)
		return
	}
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		sessionErr(w, errNoSession)
		return
	}
	if !slices.Contains(l.s.Links, ref) {
		if len(l.s.Links) >= linksMax {
			sv.mu.Unlock()
			http.Error(w, "too many links on this session", 400)
			return
		}
		if _, err := sv.appendLocked(KindSessionLink, id, map[string]string{"ref": ref}); err != nil {
			sv.mu.Unlock()
			http.Error(w, err.Error(), 500)
			return
		}
		l.s.Links = append(l.s.Links, ref)
	}
	l.hidden = slices.DeleteFunc(l.hidden, func(h string) bool { return h == ref })
	sv.mu.Unlock()
	if sv.Links == nil {
		writeJSON(w, 200, SessionLinks{Session: id, PRs: []ghx.PRLink{}, Issues: []LinkIssue{}})
		return
	}
	out, _ := sv.refreshLinks(id)
	writeJSON(w, 200, out)
}

// removeLink is DELETE /v1/sessions/{id}/links?ref=…: the ref leaves the session's links and a
// link found on its own (the branch PR, a mention) stays hidden.
func (sv *Server) removeLink(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	id, ref := r.PathValue("id"), linkRef(r.URL.Query().Get("ref"))
	if !validLinkRef(ref) {
		http.Error(w, "ref must be a Linear id, #<n> or an http(s) URL", 400)
		return
	}
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		sessionErr(w, errNoSession)
		return
	}
	if _, err := sv.appendLocked(KindSessionUnlink, id, map[string]string{"ref": ref}); err != nil {
		sv.mu.Unlock()
		http.Error(w, err.Error(), 500)
		return
	}
	unlink(l, ref)
	if l.links != nil {
		v := hide(*l.links, l.hidden)
		l.links = &v
	}
	out := SessionLinks{Session: id, PRs: []ghx.PRLink{}, Issues: []LinkIssue{}}
	if l.links != nil {
		out = *l.links
	}
	sv.mu.Unlock()
	if sv.Links != nil {
		out, _ = sv.refreshLinks(id)
	}
	writeJSON(w, 200, out)
}

func unlink(l *live, ref string) {
	l.s.Links = slices.DeleteFunc(l.s.Links, func(s string) bool { return s == ref })
	l.s.PRs = slices.DeleteFunc(l.s.PRs, func(s string) bool { return s == ref })
	if !slices.Contains(l.hidden, ref) && len(l.hidden) < 4*linksMax {
		l.hidden = append(l.hidden, ref)
	}
}

func (sv *Server) hasSession(id string) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.sessions[id] != nil
}

func (sv *Server) applyLinks(e store.Event) {
	l := sv.sessions[e.Session]
	if l == nil {
		return
	}
	switch e.Kind {
	case KindSessionLink:
		var v struct{ Ref string }
		if json.Unmarshal(e.Data, &v) == nil && validLinkRef(v.Ref) {
			if !slices.Contains(l.s.Links, v.Ref) {
				l.s.Links = append(l.s.Links, v.Ref)
			}
			l.hidden = slices.DeleteFunc(l.hidden, func(h string) bool { return h == v.Ref })
		}
	case KindSessionUnlink:
		var v struct{ Ref string }
		if json.Unmarshal(e.Data, &v) == nil && validLinkRef(v.Ref) {
			unlink(l, v.Ref)
		}
	case KindSessionLinks:
		var v SessionLinks
		if json.Unmarshal(e.Data, &v) == nil {
			l.links = &v
		}
	}
}

// WorkPR is one open PR of a project and the sessions that link it.
type WorkPR struct {
	ghx.PRLink
	Sessions []string `json:"sessions"`
}

// WorkIssue is one linked issue of a project and the sessions that link it.
type WorkIssue struct {
	LinkIssue
	Sessions []string `json:"sessions"`
}

// ProjectWork is GET /v1/links?dir=: a project's open PRs and linked issues across its sessions.
type ProjectWork struct {
	PRs    []WorkPR    `json:"prs"`
	Issues []WorkIssue `json:"issues"`
}

func (sv *Server) projectWork(w http.ResponseWriter, r *http.Request) {
	root := r.URL.Query().Get("dir")
	if real, err := filepath.EvalSymlinks(root); root != "" && err == nil {
		root = real
	}
	out := ProjectWork{PRs: []WorkPR{}, Issues: []WorkIssue{}}
	for _, s := range sv.Sessions() {
		if root != "" && !InProject(s.Dir, root) {
			continue
		}
		l, ok := sv.SessionLinksOf(s.ID)
		if !ok {
			continue
		}
		for _, p := range l.PRs {
			if p.State != "OPEN" {
				continue
			}
			if i := slices.IndexFunc(out.PRs, func(x WorkPR) bool { return x.URL == p.URL }); i >= 0 {
				out.PRs[i].Sessions = append(out.PRs[i].Sessions, s.ID)
			} else {
				out.PRs = append(out.PRs, WorkPR{p, []string{s.ID}})
			}
		}
		for _, is := range l.Issues {
			if i := slices.IndexFunc(out.Issues, func(x WorkIssue) bool { return x.Kind == is.Kind && x.URL == is.URL }); i >= 0 {
				out.Issues[i].Sessions = append(out.Issues[i].Sessions, s.ID)
			} else {
				out.Issues = append(out.Issues, WorkIssue{is, []string{s.ID}})
			}
		}
	}
	writeJSON(w, 200, out)
}
