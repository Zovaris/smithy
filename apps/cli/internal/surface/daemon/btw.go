package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TopicBtw is the live topic carrying /btw answers (BtwAnswer), one message per question.
const TopicBtw = "btw"

const (
	MaxBtwQuestion = 2 << 10
	btwExchanges   = 8
	btwClip        = 3 << 10
	btwGit         = 4 << 10
	btwTimeout     = 3 * time.Minute
	btwTurns       = 12
	btwPartial     = 3 << 10
)

// sideAsker answers a side question with no tools, outside the session's turns.
type sideAsker interface {
	Side(ctx context.Context, prompt string, e Emit) (string, error)
}

var btwSeq atomic.Int64

// btwTarget is the agent and model a side question runs on: the roster's first cheap model
// of the same harness (through the session's provider when it has one), else haiku for claude, else the session's own model.
func btwTarget(agent, model, provider string) (string, string) {
	r, _ := roster.Current()
	name := strings.TrimPrefix(agent, "acp:")
	if strings.HasPrefix(agent, "api:") {
		p, _, err := apiloop.ParseTarget(agent)
		if err != nil {
			return agent, model
		}
		if e, ok := r.CheapModel("api", p); ok {
			return "api:" + p + "/" + e.Model, model
		}
		return agent, model
	}
	if e, ok := r.CheapModel(name, provider); ok {
		return agent, e.CLIModel()
	}
	if name == "claude" {
		return agent, "haiku"
	}
	return agent, model
}

// btwChain is the chain a side question on s runs along: roles.btw, else btw.model (its alias),
// where session is the session's own agent and model (btwPick), through the session's provider
// when it has one.
func btwChain(s Session) []roles.Entry {
	var out []roles.Entry
	for _, e := range roles.Chain("btw", roleSource) {
		if e.Agent == roles.Session {
			e = onProvider(s)(btwPick(roles.Session, s.Agent, s.Model))
		}
		out = append(out, e)
	}
	return out
}

// onProvider makes the entry for an agent and model, run through the session's provider when it
// has one.
func onProvider(s Session) func(agent, model string) roles.Entry {
	return func(agent, model string) roles.Entry {
		if s.Provider != "" {
			agent = s.Provider
		}
		return roles.Entry{Agent: agent, Model: model}
	}
}

// btwPick is the agent and model a side question runs on from the btw.model setting: session (or
// empty) keeps the session's own agent and model; <harness>:<model> names one (claude:haiku,
// opencode:deepseek/deepseek-chat), api:<provider>/<model> the API loop, a bare harness its
// default model.
func btwPick(setting, agent, model string) (string, string) {
	setting = strings.TrimSpace(setting)
	if setting == "" || setting == "session" {
		return agent, model
	}
	if strings.HasPrefix(setting, "api:") {
		return setting, ""
	}
	h, m, _ := strings.Cut(setting, ":")
	return h, m
}

// btwPrompt is the side question with the session's read-only snapshot (its recent messages, the
// reply the running turn has written so far, and the folder's changes) and the side thread's
// earlier turns.
func btwPrompt(q string, history []Exchange, partial, files, stat string, thread []BtwTurn) string {
	var b strings.Builder
	b.WriteString("Answer a quick side question about a coding session that is still in progress. You see a read-only snapshot of it. ")
	b.WriteString("Answer briefly and plainly from the snapshot; say so when it does not hold the answer. You have no tools; never ask to run anything.\n\n")
	if len(history) > btwExchanges {
		history = history[len(history)-btwExchanges:]
	}
	if len(history) > 0 {
		b.WriteString("Recent messages:\n")
		for _, x := range history {
			who := "User"
			switch x.Role {
			case "agent":
				who = "Agent"
			case "summary":
				who = "Summary of earlier messages"
			}
			fmt.Fprintf(&b, "%s: %s\n\n", who, clipBytes(x.Text, btwClip))
		}
	}
	if partial = strings.TrimSpace(partial); partial != "" {
		b.WriteString("Agent, still writing (its reply so far):\n" + partial + "\n\n")
	}
	if files = strings.TrimSpace(files); files != "" {
		b.WriteString("Files touched (git status):\n" + clipBytes(files, btwGit) + "\n\n")
	}
	if stat = strings.TrimSpace(stat); stat != "" {
		b.WriteString("Diff summary (git diff --stat):\n" + clipBytes(stat, btwGit) + "\n\n")
	}
	if len(thread) > btwTurns {
		thread = thread[len(thread)-btwTurns:]
	}
	if len(thread) > 0 {
		b.WriteString("Earlier in this side conversation:\n")
		for _, x := range thread {
			fmt.Fprintf(&b, "Q: %s\nA: %s\n\n", clipBytes(x.Question, MaxBtwQuestion), clipBytes(x.Answer, btwClip))
		}
	}
	b.WriteString("Side question: " + q + "\n")
	return b.String()
}

func btwGitOut(dir string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--no-pager", "-c", "core.quotepath=off"}, args...)...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// btwEmit records a side question's usage on the session (its cost and the daily totals) and
// keeps what it cost; nothing else reaches the session.
type btwEmit struct {
	quietEmit
	cost  *float64
	total usage.Usage
}

func (b *btwEmit) Usage(u usage.Usage) {
	b.total = b.total.Add(u)
	if u.CostUSD != nil {
		c := *u.CostUSD
		if b.cost != nil {
			c += *b.cost
		}
		b.cost = &c
	}
	b.quietEmit.Usage(u)
}

// Btw asks a side question about session id, after the side thread's earlier turns: a fresh
// runner on btw.model answers it from a snapshot, with no tools, while any turn goes on. The answer is published on TopicBtw and, when
// wait is set, returned; it never enters the session's transcript or context.
func (sv *Server) Btw(id, q string, thread []BtwTurn, wait bool) (BtwAnswer, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return BtwAnswer{}, fmt.Errorf("%w: a question is required", errBadRequest)
	}
	if len(q) > MaxBtwQuestion {
		return BtwAnswer{}, fmt.Errorf("%w: the question is over %d bytes", errBadRequest, MaxBtwQuestion)
	}
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return BtwAnswer{}, errNoSession
	}
	s := l.s
	history := append([]Exchange(nil), l.history...)
	partial := l.partialText()
	sv.mu.Unlock()
	a := BtwAnswer{ID: "btw-" + strconv.FormatInt(time.Now().UnixMilli(), 36) + "-" + strconv.FormatInt(btwSeq.Add(1), 10), Session: id, Question: q}
	run := func() BtwAnswer {
		a := a
		chain := btwChain(s)
		agent, model := chain[0].Agent, chain[0].Model
		a.Model = model
		if strings.HasPrefix(agent, "api:") {
			_, a.Model, _ = apiloop.ParseTarget(agent)
		}
		if a.Model == "" {
			a.Model = strings.TrimPrefix(agent, "acp:")
		}
		prompt := ofYou() + btwPrompt(q, history, partial, btwGitOut(s.Dir, "status", "--short"), btwGitOut(s.Dir, "diff", "HEAD", "--stat"), thread)
		ans, cost, used, err := sv.cheapSide(id, chain, prompt)
		a.Answer, a.CostUSD = ans, cost
		if used != "" {
			a.Model = used
		}
		if err != nil {
			a.Error = line1(text.Clean(err.Error()), 300)
		}
		return a
	}
	finish := func() BtwAnswer {
		a := run()
		sv.Hub().Publish(TopicBtw, a)
		return a
	}
	if wait {
		return finish(), nil
	}
	go finish()
	return a, nil
}

// cheapSide answers prompt on the chain's first entry in a fresh runner with no tools, charging
// its usage to session id; on a usage limit the next entry answers (noted in the session), and
// used is the model that did when it moved.
func (sv *Server) cheapSide(id string, chain []roles.Entry, prompt string) (string, *float64, string, error) {
	return sv.sideRun(id, chain, prompt, 0, btwTimeout)
}

// sideRun is cheapSide with room for tokens of reply (0: the default) within timeout.
func (sv *Server) sideRun(id string, chain []roles.Entry, prompt string, tokens int, timeout time.Duration) (string, *float64, string, error) {
	tmp, err := os.MkdirTemp("", "smithy-btw-")
	if err != nil {
		return "", nil, "", err
	}
	defer os.RemoveAll(tmp)
	used := ""
	moved := func(agent, model, _, note string) {
		used = model
		if strings.HasPrefix(agent, "api:") {
			_, used, _ = apiloop.ParseTarget(agent)
		}
		_, _ = sv.Append(KindSessionNotice, id, map[string]string{"text": note, "fallback": "true"})
	}
	r, pos, err := sv.chainRunner("btw", chain, 0, tmp, tmp, moved)
	if err != nil {
		return "", nil, "", err
	}
	defer r.Close()
	if rr, ok := r.(roleRunner); ok {
		rr.SetRole("btw", chain, pos, moved)
	}
	side, ok := r.(sideAsker)
	if !ok {
		return "", nil, "", errors.New("this agent cannot answer side questions")
	}
	if ar, ok := r.(*apiRunner); ok && tokens > 0 {
		ar.sideMax = tokens
	}
	ctx, cancel := context.WithTimeout(sv.ctx(), timeout)
	defer cancel()
	e := &btwEmit{quietEmit: quietEmit{e: &emitter{sv: sv, id: id}}}
	ans, err := side.Side(ctx, prompt, e)
	return strings.TrimSpace(ans), e.cost, used, err
}

func (sv *Server) btw(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Question string    `json:"question"`
		Wait     bool      `json:"wait"`
		Thread   []BtwTurn `json:"thread"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"question\":…}"})
		return
	}
	a, err := sv.Btw(r.PathValue("id"), req.Question, req.Thread, req.Wait)
	if err != nil {
		sessionErr(w, err)
		return
	}
	if req.Wait {
		writeJSON(w, http.StatusOK, a)
		return
	}
	writeJSON(w, http.StatusAccepted, a)
}

var errNoSide = errors.New("this agent cannot answer side questions")

// Side answers a side question on the API with no tools; on a role chain it moves along it as
// a turn does.
func (r *apiRunner) Side(ctx context.Context, prompt string, e Emit) (string, error) {
	r.side = true
	if r.role == nil {
		return r.sideOnce(ctx, prompt, e)
	}
	return r.role.walk(func() (string, string, error) {
		return r.attempt(ctx, func() (string, error) {
			if r.cli != nil {
				return r.cli.turnOnce(ctx, prompt, nil, quietEmit{e: e})
			}
			return r.sideOnce(ctx, prompt, e)
		})
	}, r.moveTo)
}

func (r *apiRunner) sideOnce(ctx context.Context, prompt string, e Emit) (string, error) {
	req := apiloop.Request{Model: r.chat.Model, Messages: []apiloop.Message{apiloop.UserText(prompt)}, MaxTokens: cmp.Or(r.sideMax, 1024)}
	var out strings.Builder
	rep, err := r.chat.Provider.Stream(ctx, req, func(s string) { out.WriteString(s) })
	if err != nil {
		return "", err
	}
	u := rep.Usage
	if u.CostUSD == nil {
		u.CostUSD = apiloop.Cost(r.chat.Name, r.chat.Model, u)
	}
	e.Usage(u)
	if out.Len() == 0 {
		for _, p := range rep.Parts {
			out.WriteString(p.Text)
		}
	}
	return out.String(), nil
}

// Side answers a side question with the CLI run one-shot and read-only at low effort, in an empty
// folder, with no tools where the CLI allows it (claude).
func (r *cliRunner) Side(ctx context.Context, prompt string, e Emit) (string, error) {
	if r.role == nil && !sideAgent(r.agent) {
		return "", errNoSide
	}
	r.readonly, r.effort, r.noTools, r.side = true, "low", true, true
	return r.Turn(ctx, prompt, nil, quietEmit{e: e})
}

// sideAgent reports whether the CLI agent can answer a side question one-shot with no tools.
func sideAgent(agent string) bool {
	switch agent {
	case "codex", "claude", "opencode":
		return true
	}
	return false
}
