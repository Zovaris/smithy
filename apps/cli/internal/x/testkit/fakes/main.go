// Command fakes is the internet of tests/docker/e2e.sh: testkit's Discord and Linear and a small
// GitHub behind their real host names over TLS, plus a plain control port for the test.
//
//	fakes certs <dir>   writes a throwaway CA and a certificate for the hosts
//	fakes serve <dir>   serves them; git repositories are bare ones under <dir>/git/<owner>/<repo>.git
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/cgi" //nolint:gosec // G504 is about Go before 1.6.3
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// Keys the fakes accept, all invented; the script gives smithy the same ones.
const (
	discordKey = "AAAAAAAAAAAAAAAAAAAAAAAA.AbCdEf.bbbbbbbbbbbbbbbbbbbbbbbbbbb"
	linearKey  = "lin_api_e2e"
	githubKey  = "e2e-github-token"
)

var hosts = []string{"discord.com", "gateway.discord.gg", "api.linear.app", "github.com", "api.github.com"}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: fakes certs|serve <dir>")
	}
	var err error
	switch dir := os.Args[2]; os.Args[1] {
	case "certs":
		err = certs(dir)
	case "serve":
		err = serve(dir)
	default:
		err = fmt.Errorf("unknown command %s", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func certs(dir string) error {
	write := func(name, kind string, der []byte) error {
		return os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o644)
	}
	from, to := time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "smithy e2e CA"}, NotBefore: from, NotAfter: to,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: hosts[0]}, NotBefore: from, NotAfter: to,
		DNSNames: hosts, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := write("ca.pem", "CERTIFICATE", caDER); err != nil {
		return err
	}
	if err := write("cert.pem", "CERTIFICATE", der); err != nil {
		return err
	}
	return write("key.pem", "EC PRIVATE KEY", keyDER)
}

// journal is what reached the fakes, in order: one line per change made through them.
type journal struct {
	mu      sync.Mutex
	lines   []string
	unknown []string
}

func (j *journal) add(who, what string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.lines = append(j.lines, fmt.Sprintf("%s  %-8s %s", time.Now().UTC().Format("15:04:05"), who, one(what)))
}

// miss notes a request no fake answers, so the test can fail on it.
func (j *journal) miss(what string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.unknown = append(j.unknown, one(what))
}

func one(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "\n", " ⏎ ") }

func serve(dir string) error {
	j := &journal{}
	dc := &testkit.Discord{}
	lin := &testkit.Linear{Triage: true, States: []string{"Triage/triage", "Backlog/backlog", "Approved/unstarted",
		"In Progress/started", "In Review/started", "Done/completed"}}
	gh := &github{root: filepath.Join(dir, "git"), j: j}
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:8080", control(j, dc, lin, gh))) }()            //nolint:gosec // a test's own port
	return http.ListenAndServeTLS(":443", filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"), //nolint:gosec // a test's own port
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("Authorization")
			switch r.Host {
			case "discord.com":
				r.URL.Path = strings.TrimPrefix(r.URL.Path, "/api/v10")
				if key != "Bot "+discordKey {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				dc.ServeHTTP(w, r)
			case "gateway.discord.gg":
				j.add("discord", "the bot connects to the Gateway")
				dc.ServeHTTP(w, r)
			case "api.linear.app":
				if key != linearKey {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				b, _ := io.ReadAll(r.Body)
				if m := mutationRe.FindSubmatch(b); m != nil {
					j.add("linear", string(m[1]))
				}
				r.Body = io.NopCloser(bytes.NewReader(b))
				lin.ServeHTTP(w, r)
			case "github.com":
				gh.git(w, r)
			case "api.github.com":
				if key != "token "+githubKey && key != "Bearer "+githubKey {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				gh.api(w, r)
			default:
				j.miss(r.Host + r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
}

var mutationRe = regexp.MustCompile(`"query":"mutation[^{]*\{ ?(\w+)`)

// control is the test's side: what people do in Discord and Linear, and what the fakes saw.
func control(j *journal, dc *testkit.Discord, lin *testkit.Linear, gh *github) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /connected", func(w http.ResponseWriter, _ *http.Request) {
		if !dc.Connected() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("POST /say", func(_ http.ResponseWriter, r *http.Request) {
		j.add("person", "writes in Discord: "+r.FormValue("text"))
		dc.Say(r.FormValue("place"), r.FormValue("user"), r.FormValue("text"))
	})
	mux.HandleFunc("POST /press", func(w http.ResponseWriter, r *http.Request) {
		for _, p := range slices.Backward(dc.Posts()) {
			if p.Buttons[r.FormValue("label")] != "" {
				j.add("person", "presses "+r.FormValue("label"))
				dc.Press(p, r.FormValue("label"), r.FormValue("user"))
				return
			}
		}
		http.Error(w, "no such button", http.StatusNotFound)
	})
	// one line per message: channel, place, text
	mux.HandleFunc("GET /posts", func(w http.ResponseWriter, _ *http.Request) {
		for _, p := range dc.Posts() {
			fmt.Fprintf(w, "%s\t%s\t%s\n", p.Channel, p.Place, one(p.Text))
		}
	})
	// one line per issue: id, state, labels, links, comments
	mux.HandleFunc("GET /issues", func(w http.ResponseWriter, _ *http.Request) {
		for _, is := range lin.Issues() {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d comments\n", is.Identifier, is.State, strings.Join(is.Labels, ","), strings.Join(is.Links, ","), len(is.Comments))
		}
	})
	mux.HandleFunc("GET /body", func(w http.ResponseWriter, r *http.Request) {
		for _, is := range lin.Issues() {
			if is.Identifier == r.FormValue("id") {
				fmt.Fprintln(w, is.Body)
			}
		}
	})
	mux.HandleFunc("POST /move", func(w http.ResponseWriter, r *http.Request) {
		i := slices.IndexFunc(lin.States, func(s string) bool { return strings.HasPrefix(s, r.FormValue("state")+"/") })
		if i < 0 {
			http.Error(w, "no such state", http.StatusNotFound)
			return
		}
		j.add("person", "moves "+r.FormValue("id")+" to "+r.FormValue("state"))
		lin.Edit(r.FormValue("id"), func(is *testkit.LinearIssue) { is.State, is.StateType, _ = strings.Cut(lin.States[i], "/") })
	})
	mux.HandleFunc("POST /edit", func(_ http.ResponseWriter, r *http.Request) {
		j.add("person", "edits "+r.FormValue("id")+": "+r.FormValue("old")+" -> "+r.FormValue("new"))
		lin.Edit(r.FormValue("id"), func(is *testkit.LinearIssue) {
			is.Body = strings.Replace(is.Body, r.FormValue("old"), r.FormValue("new"), 1)
		})
	})
	mux.HandleFunc("POST /merge", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.FormValue("n"))
		j.add("person", "merges pull request "+r.FormValue("n"))
		gh.mu.Lock()
		defer gh.mu.Unlock()
		if err := gh.merge(n); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
		}
	})
	// one line per pull request: number, state, head, base, title
	mux.HandleFunc("GET /pulls", func(w http.ResponseWriter, _ *http.Request) {
		gh.mu.Lock()
		defer gh.mu.Unlock()
		for i, p := range gh.prs {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", i+1, p.state, p.head, p.base, p.title)
		}
	})
	mux.HandleFunc("GET /files", func(w http.ResponseWriter, _ *http.Request) {
		for _, p := range dc.Posts() {
			if p.File != "" {
				fmt.Fprintln(w, p.File)
			}
		}
	})
	mux.HandleFunc("GET /journal", func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		fmt.Fprintln(w, strings.Join(j.lines, "\n"))
	})
	mux.HandleFunc("GET /unknown", func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		for _, u := range append(slices.Clone(j.unknown), lin.Unknown()...) {
			fmt.Fprintln(w, one(u))
		}
	})
	return mux
}

// github is one owner's repositories over git's smart HTTP, and the GraphQL gh sends for a PR.
type github struct {
	root string
	j    *journal
	mu   sync.Mutex
	prs  []pull
}

type pull struct{ title, head, base, state string }

// sha is the commit at the end of branch.
func (g *github) sha(branch string) string {
	out, _ := exec.Command("git", "-c", "safe.directory=*", "--git-dir", filepath.Join(g.root, "acme/shop.git"), "rev-parse", "-q", "--verify", "refs/heads/"+branch).Output() //nolint:gosec // a test's own arguments
	return strings.TrimSpace(string(out))
}

// merge moves the base branch of pull request n to its head, which must hold it. g.mu is held.
func (g *github) merge(n int) error {
	if n < 1 || n > len(g.prs) || g.prs[n-1].state != "OPEN" {
		return fmt.Errorf("pull request %d is not open", n)
	}
	p := &g.prs[n-1]
	git := func(args ...string) error {
		return exec.Command("git", append([]string{"-c", "safe.directory=*", "--git-dir", filepath.Join(g.root, "acme/shop.git")}, args...)...).Run() //nolint:gosec // a test's own arguments
	}
	if err := git("merge-base", "--is-ancestor", p.base, p.head); err != nil {
		return fmt.Errorf("%s is behind %s", p.head, p.base)
	}
	if err := git("update-ref", "refs/heads/"+p.base, "refs/heads/"+p.head); err != nil {
		return err
	}
	p.state = "MERGED"
	g.j.add("github", fmt.Sprintf("pull request %d merged into %s", n, p.base))
	return nil
}

func (g *github) git(w http.ResponseWriter, r *http.Request) {
	if _, pass, _ := r.BasicAuth(); pass != githubKey {
		w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
		g.j.add("github", "git push "+strings.TrimSuffix(r.URL.Path, "/git-receive-pack"))
	}
	h := cgi.Handler{Path: "/usr/lib/git-core/git-http-backend", Env: []string{"GIT_PROJECT_ROOT=" + g.root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=e2e",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=*"}}
	h.ServeHTTP(w, r)
}

func (g *github) api(w http.ResponseWriter, r *http.Request) {
	type m = map[string]any
	var q struct {
		Query     string
		Variables struct {
			Owner, Name, Repo string
			Number            int `json:"pr_number"`
			Input             struct{ Title, HeadRefName, BaseRefName, PullRequestID string }
			HeadBranch        string
			State             []string
		}
	}
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &q)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Oauth-Scopes", "repo, read:org")
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	data := func(v m) { reply(m{"data": v}) }
	repo := m{"id": "R1", "name": "shop", "owner": m{"login": "acme"}, "nameWithOwner": "acme/shop", "url": "https://github.com/acme/shop",
		"defaultBranchRef": m{"name": "main"}, "viewerPermission": "WRITE", "hasIssuesEnabled": true, "isPrivate": true}
	g.mu.Lock()
	defer g.mu.Unlock()
	node := func(n int) m {
		p := g.prs[n-1]
		return m{"id": fmt.Sprint("PR", n), "number": n, "title": p.title, "url": prURL(n), "state": p.state, "mergeable": "MERGEABLE", "reviewDecision": "",
			"headRefName": p.head, "baseRefName": p.base, "headRefOid": g.sha(p.head), "isDraft": false, "headRepositoryOwner": m{"login": "acme"},
			"comments": m{"nodes": []m{}, "totalCount": 0}, "reviews": m{"nodes": []m{}, "totalCount": 0}, "reviewThreads": m{"nodes": []m{}},
			"commits": m{"totalCount": 1, "nodes": []m{}}, "statusCheckRollup": m{"nodes": []m{}}}
	}
	switch {
	case strings.HasPrefix(r.URL.Path, "/repos/acme/shop/branches/"): // no required check
		reply(m{"name": "main", "protected": false})
	case strings.HasPrefix(r.URL.Path, "/repos/acme/shop/rules/branches/"):
		reply([]m{})
	case r.URL.Path == "/" || r.URL.Path == "/user":
		reply(m{"login": "e2e"})
	case strings.Contains(q.Query, "createPullRequest("):
		in := q.Variables.Input
		g.prs = append(g.prs, pull{in.Title, in.HeadRefName, in.BaseRefName, "OPEN"})
		n := len(g.prs)
		g.j.add("github", fmt.Sprintf("pull request %s: %s (%s -> %s)", prURL(n), in.Title, in.HeadRefName, in.BaseRefName))
		data(m{"createPullRequest": m{"pullRequest": m{"id": fmt.Sprint("PR", n), "url": prURL(n)}}})
	case strings.Contains(q.Query, "pullRequest(number"):
		if q.Variables.Number < 1 || q.Variables.Number > len(g.prs) {
			reply(m{"errors": []m{{"message": "no such pull request"}}})
			return
		}
		data(m{"repository": m{"pullRequest": node(q.Variables.Number)}})
	case strings.Contains(q.Query, "mergePullRequest("):
		n, _ := strconv.Atoi(strings.TrimPrefix(q.Variables.Input.PullRequestID, "PR"))
		if err := g.merge(n); err != nil {
			reply(m{"errors": []m{{"message": err.Error()}}})
			return
		}
		data(m{"mergePullRequest": m{"clientMutationId": ""}})
	case strings.Contains(q.Query, "pullRequests("):
		nodes := []m{}
		for i, p := range g.prs {
			if p.head == q.Variables.HeadBranch && (len(q.Variables.State) == 0 || slices.Contains(q.Variables.State, p.state)) {
				nodes = append(nodes, node(i+1))
			}
		}
		repo["pullRequests"] = m{"nodes": nodes, "totalCount": len(nodes), "pageInfo": m{"hasNextPage": false}}
		data(m{"repository": repo})
	case strings.Contains(q.Query, "repo_000"):
		data(m{"viewer": m{"login": "e2e"}, "repo_000": repo})
	case strings.Contains(q.Query, "search("):
		data(m{"search": m{"issueCount": 0, "nodes": []m{}, "pageInfo": m{"hasNextPage": false}}})
	case strings.Contains(q.Query, "__type("): // gh asks what this GitHub can do
		data(m{})
	case strings.Contains(q.Query, "repository("):
		data(m{"repository": repo})
	case strings.Contains(q.Query, "viewer"):
		data(m{"viewer": m{"login": "e2e"}})
	default:
		g.j.miss("api.github.com " + r.Method + " " + r.URL.Path + " " + string(b))
		reply(m{"errors": []m{{"message": "the fake does not know this"}}})
	}
}

func prURL(n int) string { return fmt.Sprintf("https://github.com/acme/shop/pull/%d", n) }
