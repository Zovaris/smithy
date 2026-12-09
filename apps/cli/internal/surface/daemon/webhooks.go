package daemon

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// Webhook secrets live in the key store (smithy auth set <service>, or Settings > Keys).
const (
	GitHubHookKey = "github_webhook"
	LinearHookKey = "linear_webhook"
)

// hookFresh is how long after its last verified delivery a webhook counts as working; while
// it does, GitHub and Linear polling drops to the slow fallback (TK-12).
const hookFresh = 6 * time.Hour

// linearSkew is how old a Linear delivery's webhookTimestamp may be (Linear's replay guidance).
const linearSkew = time.Minute

type hookState struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (h *hookState) mark(src string, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen == nil {
		h.seen = map[string]time.Time{}
	}
	h.seen[src] = at
}

func (h *hookState) last(src string) time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seen[src]
}

// HooksLive reports whether src's webhook ("github" or "linear") delivered recently, so its
// polling can slow down to the fallback.
func (sv *Server) HooksLive(src string) bool {
	t := sv.hooks.last(src)
	return !t.IsZero() && sv.now().Sub(t) < hookFresh
}

func (sv *Server) now() time.Time {
	if sv.Now != nil {
		return sv.Now()
	}
	return time.Now()
}

// signed reports whether sig is the hex HMAC-SHA256 of body under secret.
func signed(secret string, body []byte, sig string) bool {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	want := hex.EncodeToString(m.Sum(nil))
	return sig != "" && hmac.Equal([]byte(strings.ToLower(sig)), []byte(want))
}

func hookBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := readAllCapped(w, r, 1<<20)
	if err != nil {
		writeJSON(w, 413, map[string]string{"error": "body up to 1 MiB"})
		return nil, false
	}
	return b, true
}

// GitHubHook is one GitHub delivery as the gh/<owner>/<repo> topic pushes it.
type GitHubHook struct {
	Event  string `json:"event"`
	Action string `json:"action,omitempty"`
	Repo   string `json:"repo"`
	Number int    `json:"number,omitempty"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	Merged bool   `json:"merged,omitempty"`
}

// githubHook is POST /v1/hooks/github: a delivery signed with the github_webhook secret
// (X-Hub-Signature-256), from GitHub itself or `gh webhook forward`. Without a secret the
// route does not exist.
func (sv *Server) githubHook(w http.ResponseWriter, r *http.Request) {
	secret, _, _ := authstore.Get(GitHubHookKey)
	if secret == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	b, ok := hookBody(w, r)
	if !ok {
		return
	}
	sig, _ := strings.CutPrefix(r.Header.Get("X-Hub-Signature-256"), "sha256=")
	if !signed(secret, b, sig) {
		writeJSON(w, 401, map[string]string{"error": "bad signature"})
		return
	}
	var p struct {
		Action string `json:"action"`
		Repo   struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		PR *struct {
			Number int    `json:"number"`
			URL    string `json:"html_url"`
			Title  string `json:"title"`
			Merged bool   `json:"merged"`
		} `json:"pull_request"`
		Issue *struct {
			Number int    `json:"number"`
			URL    string `json:"html_url"`
		} `json:"issue"`
	}
	if json.Unmarshal(b, &p) != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be a GitHub event"})
		return
	}
	ev := GitHubHook{Event: r.Header.Get("X-GitHub-Event"), Action: p.Action, Repo: p.Repo.FullName}
	switch {
	case p.PR != nil:
		ev.Number, ev.URL, ev.Title, ev.Merged = p.PR.Number, p.PR.URL, p.PR.Title, p.PR.Merged
	case p.Issue != nil:
		ev.Number, ev.URL = p.Issue.Number, p.Issue.URL
	}
	sv.hooks.mark("github", sv.now())
	if ev.Repo != "" {
		sv.Hub().Publish("gh/"+ev.Repo, ev)
	}
	if ev.Event == "pull_request" && ev.Action == "closed" && ev.Merged && sv.Workflows != nil {
		sv.Workflows.Hook(sv.lifetime(), workflow.Event{ID: strconv.Itoa(ev.Number), Title: ev.Title, URL: ev.URL}, ev.Repo, workflow.EventPRMerged)
	}
	if ev.Event != "ping" {
		sv.kickPolls(ev.Event != "issues" && ev.Event != "issue_comment")
	}
	writeJSON(w, 202, map[string]string{"status": "ok"})
}

// LinearHook is one Linear delivery as the linear/<team> topic pushes it.
type LinearHook struct {
	Type       string `json:"type"`
	Action     string `json:"action"`
	Team       string `json:"team,omitempty"`
	Identifier string `json:"identifier,omitempty"`
	URL        string `json:"url,omitempty"`
}

// linearHook is POST /v1/hooks/linear: a delivery signed with the linear_webhook secret
// (Linear-Signature, hex HMAC-SHA256 of the raw body) whose webhookTimestamp is under a minute
// old. Without a secret the route does not exist.
func (sv *Server) linearHook(w http.ResponseWriter, r *http.Request) {
	secret, _, _ := authstore.Get(LinearHookKey)
	if secret == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	b, ok := hookBody(w, r)
	if !ok {
		return
	}
	if !signed(secret, b, r.Header.Get("Linear-Signature")) {
		writeJSON(w, 401, map[string]string{"error": "bad signature"})
		return
	}
	var p struct {
		Type      string `json:"type"`
		Action    string `json:"action"`
		URL       string `json:"url"`
		Timestamp int64  `json:"webhookTimestamp"`
		Data      struct {
			Identifier string `json:"identifier"`
			Team       struct {
				Key string `json:"key"`
			} `json:"team"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &p) != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be a Linear webhook"})
		return
	}
	if d := sv.now().Sub(time.UnixMilli(p.Timestamp)); p.Timestamp == 0 || d > linearSkew || d < -linearSkew {
		writeJSON(w, 401, map[string]string{"error": "stale webhookTimestamp"})
		return
	}
	ev := LinearHook{Type: p.Type, Action: p.Action, Team: p.Data.Team.Key, Identifier: p.Data.Identifier, URL: p.URL}
	sv.hooks.mark("linear", sv.now())
	topic := "linear"
	if ev.Team != "" {
		topic += "/" + ev.Team
	}
	sv.Hub().Publish(topic, ev)
	sv.kickPolls(false)
	writeJSON(w, 202, map[string]string{"status": "ok"})
}

// kickPolls makes the next link refresh happen now and, for PR events, the next tend tick.
func (sv *Server) kickPolls(prs bool) {
	if sv.Links != nil {
		sv.Links.Kick()
	}
	if prs && sv.Tend != nil {
		sv.Tend.Kick()
	}
}

// ForwardGitHub runs `gh webhook forward` for each repo in webhooks.github_forward while ctx
// lives, so a laptop gets deliveries without a public URL. It needs the gh webhook extension
// and the github_webhook secret; without either it logs once and does nothing.
func (sv *Server) ForwardGitHub(ctx context.Context, port int) {
	repos := splitList(config.Get("webhooks.github_forward", ""))
	if len(repos) == 0 {
		return
	}
	secret, _, _ := authstore.Get(GitHubHookKey)
	if secret == "" {
		sv.logf("webhooks: webhooks.github_forward is set but there is no github_webhook secret (smithy auth set github_webhook)")
		return
	}
	if out, err := exec.CommandContext(ctx, "gh", "extension", "list").Output(); err != nil || !strings.Contains(string(out), "webhook") {
		sv.logf("webhooks: gh webhook forward needs `gh extension install cli/gh-webhook`; polling stays on")
		return
	}
	events := config.Get("webhooks.github_events", "pull_request,pull_request_review,check_suite,check_run,status,issues,issue_comment")
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/v1/hooks/github"
	for _, repo := range repos {
		go func() {
			for ctx.Err() == nil {
				cmd := exec.CommandContext(ctx, "gh", "webhook", "forward", "--repo="+repo, "--events="+events, "--url="+url, "--secret="+secret)
				err := cmd.Run()
				if ctx.Err() != nil {
					return
				}
				sv.logf(fmt.Sprintf("webhooks: gh webhook forward %s ended (%v); again in a minute", repo, err))
				select {
				case <-ctx.Done():
				case <-time.After(time.Minute):
				}
			}
		}()
	}
}

// linearConfigured reports whether a Linear API key is set, so links read Linear at all.
func linearConfigured() bool {
	k, _, _ := authstore.Get("linear")
	return k != ""
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (sv *Server) logf(s string) {
	if sv.log != nil {
		sv.log(s)
	}
}
