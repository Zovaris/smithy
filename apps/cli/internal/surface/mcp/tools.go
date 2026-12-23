package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/proxy"
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/x/search"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

func BuiltinNames() []string {
	return []string{"answer", "ask", "ask_parent", "await", "board_claim", "board_list", "board_set", "board_show", "cancel", "config_get", "config_set", "get", "inbox", "mode", "model", "search", "secret_call", "send", "spawn", "start_session", "task_output", "task_run", "time"}
}

// SearchTool searches files under root (the run's working folder) with smithy search's engines and caps.
func SearchTool(root string) Tool {
	return Tool{Name: "search", Description: "Search file contents under the working folder (ripgrep when bundled; git ls-files; a walker). Returns path:line:text, capped.",
		Schema: Object(map[string]any{"pattern": Str("regular expression, or text with fixed"), "path": Str("subfolder relative to the working folder"),
			"fixed": Bool("pattern is plain text"), "ignore_case": Bool("ignore case"), "max": Int("most matches, 1-500 (default 200)")}, "pattern"),
		Call: func(_ context.Context, a Args) (string, error) {
			pat, err := a.Line("pattern", 1000, true)
			if err != nil {
				return "", err
			}
			sub, err := a.Line("path", 1000, false)
			if err != nil {
				return "", err
			}
			dir, err := inside(root, sub)
			if err != nil {
				return "", err
			}
			fixed, err := a.Bool("fixed")
			if err != nil {
				return "", err
			}
			ic, err := a.Bool("ignore_case")
			if err != nil {
				return "", err
			}
			max, err := a.Int("max", 1, 500, search.DefaultMaxMatches)
			if err != nil {
				return "", err
			}
			r, err := search.Run(search.Options{Root: dir, Pattern: pat, Fixed: fixed, IgnoreCase: ic, MaxMatches: max, MaxBytes: MaxOutput / 2, Rg: search.FindRg(binDir())})
			if err != nil {
				return "", err
			}
			var b strings.Builder
			for _, m := range r.Matches {
				fmt.Fprintf(&b, "%s:%d:%s\n", m.Path, m.Line, m.Text)
			}
			if len(r.Matches) == 0 {
				b.WriteString("no matches\n")
			}
			if r.Truncated {
				b.WriteString("[truncated: narrow the pattern or path]\n")
			}
			return b.String(), nil
		}}
}

func binDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(exe)
}

// inside is sub joined to root, refused when it leaves root (also through a symlink).
func inside(root, sub string) (string, error) {
	if sub == "" {
		return root, nil
	}
	if filepath.IsAbs(sub) {
		return "", errors.New("path must be relative to the working folder")
	}
	p := filepath.Join(root, sub)
	rr, err1 := filepath.EvalSymlinks(root)
	rp, err2 := filepath.EvalSymlinks(p)
	if err1 != nil || err2 != nil {
		return "", errors.New("path is not a folder under the working folder")
	}
	if rel, err := filepath.Rel(rr, rp); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path must stay under the working folder")
	}
	return rp, nil
}

var (
	secretRe = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	hostRe   = regexp.MustCompile(`^[a-z0-9.-]+$`)
	methods  = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"}
)

// SecretTool calls a service with a key bound by smithy auth bind, through p (smithy's egress
// proxy, run in process): the proxy adds the key for its bound hosts, holds an ask secret's
// writes for the user, and scrubs the key from the response. The key never reaches the agent.
func SecretTool(p *proxy.Proxy) Tool {
	return Tool{Name: "secret_call", Description: "Call an HTTPS API with secret:<name> (a key the user bound with smithy auth bind). You never see the key; a write may wait for the user's approval or be refused.",
		Schema: Object(map[string]any{"secret": Str("the secret's name"), "host": Str("the bound host, when the secret has several"),
			"method": Str("GET (default), HEAD, POST, PUT, PATCH or DELETE"), "path": Str("path and query, starting with /"),
			"body": Str("request body"), "content_type": Str("body content type (default application/json)")}, "secret", "path"),
		Call: func(ctx context.Context, a Args) (string, error) {
			name, err := a.Line("secret", 64, true)
			if err != nil {
				return "", err
			}
			if !secretRe.MatchString(name) {
				return "", errors.New("secret must match [a-z][a-z0-9_-]*")
			}
			host, err := a.Line("host", 253, false)
			if err != nil {
				return "", err
			}
			if host != "" && !hostRe.MatchString(host) {
				return "", errors.New("host must be a plain host name")
			}
			method, err := a.Line("method", 10, false)
			if err != nil {
				return "", err
			}
			if method = strings.ToUpper(method); method == "" {
				method = "GET"
			}
			if !slices.Contains(methods, method) {
				return "", fmt.Errorf("method must be one of %s", strings.Join(methods, ", "))
			}
			path, err := a.Line("path", 4096, true)
			if err != nil {
				return "", err
			}
			if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, " #") {
				return "", errors.New("path must start with a single / and hold no spaces or #")
			}
			body, err := a.String("body", 1<<20, false)
			if err != nil {
				return "", err
			}
			ct, err := a.Line("content_type", 200, false)
			if err != nil {
				return "", err
			}
			target := "/s/" + name
			if host != "" {
				target += "@" + host
			}
			req := httptest.NewRequestWithContext(ctx, method, "http://smithy-proxy"+target+path, strings.NewReader(body))
			req.RequestURI = target + path
			if body != "" {
				if ct == "" {
					ct = "application/json"
				}
				req.Header.Set("Content-Type", ct)
			}
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			res := rec.Result()
			out, _ := io.ReadAll(io.LimitReader(res.Body, MaxOutput))
			if res.StatusCode >= 400 && strings.HasPrefix(string(out), "smithy proxy:") {
				return "", fmt.Errorf("status %d: %s", res.StatusCode, strings.TrimSpace(string(out)))
			}
			return fmt.Sprintf("status %d %s\ncontent-type: %s\n\n%s", res.StatusCode, http.StatusText(res.StatusCode), text.Clean(res.Header.Get("Content-Type")), out), nil
		}}
}

var cardPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Asker records a decision on smithy daemon and reads its outcome back from the daemon's own record.
type Asker interface {
	AskSpec(ctx context.Context, a AskSpec) error
	Outcome(ctx context.Context, id string) (answer string, answered bool, err error)
}

// AskSpec is one question for the daemon: Previews and Topic are optional (see api.Decision).
type AskSpec = api.AskSpec

// questions reads the ask tool's stepped questions: 2 to api.QuestionsMax of them (one is the
// plain form), each a question with its options, previews, topic and other flag.
func (a Args) questions() ([]api.Question, error) {
	v, ok := a["questions"]
	if !ok || v == nil {
		return nil, nil
	}
	l, ok := v.([]any)
	if !ok || len(l) == 0 || len(l) > api.QuestionsMax {
		return nil, fmt.Errorf("questions must be a list of 1 to %d questions", api.QuestionsMax)
	}
	var out []api.Question
	for _, x := range l {
		o, ok := x.(map[string]any)
		if !ok {
			return nil, errors.New("each of questions must be an object with question and options")
		}
		qa := Args(o)
		q, err := qa.Line("question", 500, true)
		if err != nil {
			return nil, err
		}
		opts, err := qa.Strings("options", 6, 200)
		if err != nil {
			return nil, err
		}
		pv, err := qa.Markdown("previews", len(opts), api.PreviewMax)
		if err != nil {
			return nil, err
		}
		topic, err := qa.Line("topic", 40, false)
		if err != nil {
			return nil, err
		}
		other, err := qa.Bool("other")
		if err != nil {
			return nil, err
		}
		out = append(out, api.Question{Question: q, Options: opts, Previews: pv, Topic: topic, Other: other})
	}
	return out, nil
}

// AskTool asks the user a question through the warden card <batch>/<item> (card is
// "batch/item"), or, with no card (a plain chat outside warden), as ask:<key> with no card: the decision is recorded on smithy daemon (connect returns it, or an error when
// none runs, and then ask refuses), which routes it to the TUI, web and chat; the card shows it as
// needs_decision. The answer is read only from the daemon, never from the card, which the worker
// can write. It waits, polling every poll, until the answer or ctx ends.
func AskTool(card string, poll time.Duration, connect func() (Asker, error)) Tool {
	var one sync.Mutex
	return Tool{Name: "ask", Description: "Ask the user a decision and wait for the answer (TUI, web or chat). Only for real decisions: give the options and their trade-offs. For 2-4 related questions pass questions instead of question: the user steps through them and you get one answer, a line per question (\"<question> → <answer>\", or \"skipped\").",
		Schema: Object(map[string]any{"question": Str("one question (or use questions)"),
			"questions": map[string]any{"type": "array", "maxItems": api.QuestionsMax, "description": "2-4 related questions asked in one go, each {question, options, previews, topic, other}; other: true takes a free answer. Answers come back together.",
				"items": Object(map[string]any{"question": Str("the question"), "options": List("up to 6 options, \"label — description\""), "previews": List("optional markdown per option"), "topic": Str("optional short label"), "other": Bool("take an answer in the user's own words too")}, "question")}, "options": List("up to 6 short options; the user may also answer in their own words. Put a short trade-off after \" — \" (label — description); end the recommended one with \" (recommended)\""),
			"previews":        List("optional, one per option in the same order (\"\" for none): markdown the card shows beside the focused option, such as a code sketch, a diff or an image link; at most 8 KB each"),
			"topic":           Str("optional short label for the card, e.g. \"Landing page\""),
			"multi":           Bool("true when several options may be picked together (the answer lists them, comma-separated)"),
			"timeout_minutes": Int("how long to wait, 1-240 (default 60)")}),
		Call: func(ctx context.Context, a Args) (string, error) {
			batch, item, ok := strings.Cut(card, "/")
			onCard := card != ""
			if onCard && (!ok || !cardPart.MatchString(batch) || !cardPart.MatchString(item) || batch == "." || batch == ".." || item == "." || item == "..") {
				return "", errors.New("ask: bad warden card " + strconv.Quote(card))
			}
			qs, err := a.questions()
			if err != nil {
				return "", err
			}
			q, err := a.Line("question", 500, len(qs) == 0)
			if err != nil {
				return "", err
			}

			opts, err := a.Strings("options", 6, 200)
			if err != nil {
				return "", err
			}
			previews, err := a.Markdown("previews", len(opts), api.PreviewMax)
			if err != nil {
				return "", err
			}
			topic, err := a.Line("topic", 40, false)
			if err != nil {
				return "", err
			}
			if len(qs) > 0 {
				q, opts, previews, topic = qs[0].Question, qs[0].Options, qs[0].Previews, qs[0].Topic
			}
			if len(qs) == 1 {
				qs = nil
			}
			multi, err := a.Bool("multi")
			if err != nil {
				return "", err
			}
			mins, err := a.Int("timeout_minutes", 1, 240, 60)
			if err != nil {
				return "", err
			}
			if connect == nil {
				return "", errors.New("ask needs smithy daemon running (it carries the answer); decide by the task's rules and say so in your report")
			}
			asker, err := connect()
			if err != nil {
				return "", errors.New("ask needs smithy daemon running (" + err.Error() + "); decide by the task's rules and say so in your report")
			}
			if !one.TryLock() {
				return "", errors.New("another question is already waiting for the user; wait for its answer")
			}
			defer one.Unlock()
			b := make([]byte, 4)
			rand.Read(b)
			key := "mcp-" + hex.EncodeToString(b)
			js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
			pairs := []string{"state=needs_decision", "decision_key=" + key, "question=" + js(q), "impact=medium"}
			if len(opts) > 0 {
				pairs = append(pairs, "options="+js(opts))
			}
			want := "ask:" + key
			if onCard {
				want = "decide:" + batch + "/" + item + "/" + key
			}
			if err := asker.AskSpec(ctx, AskSpec{ID: want, Question: q, Options: opts, Previews: previews, Topic: topic, Multi: multi, Questions: qs}); err != nil {
				return "", errors.New("ask: the daemon refused the question (" + err.Error() + "); decide by the task's rules and say so in your report")
			}
			setCard := func(p []string) error {
				if !onCard {
					return nil
				}
				_, err := cards.Set(batch, item, p)
				return err
			}
			if err := setCard(pairs); err != nil {
				return "", err
			}
			ctx, cancel := context.WithTimeout(ctx, time.Duration(mins)*time.Minute)
			defer cancel()
			t := time.NewTicker(poll)
			defer t.Stop()
			for {
				if ans, ok, err := asker.Outcome(ctx, want); err == nil && ok {
					_ = setCard([]string{"state=working", "decision_key="})
					return text.Clean(ans), nil
				}
				select {
				case <-ctx.Done():
					_ = setCard([]string{"state=working", "decision_key="})
					return "", errors.New("no answer after " + strconv.Itoa(mins) + " minutes; decide by the task's rules and say so in your report")
				case <-t.C:
				}
			}
		}}
}
