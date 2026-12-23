package daemon

import (
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

type btwRunner struct {
	turn  func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error)
	model string
	mu    *sync.Mutex
	asked *[]string
}

func (r *btwRunner) Turn(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
	return r.turn(ctx, msg, h, e)
}
func (r *btwRunner) Close() {}
func (r *btwRunner) Side(_ context.Context, prompt string, e Emit) (string, error) {
	r.mu.Lock()
	*r.asked = append(*r.asked, r.model+"|"+prompt)
	r.mu.Unlock()
	c := 0.002
	e.Usage(usage.Usage{Input: 900, Output: 40, CostUSD: &c})
	return "the tests run with go test", nil
}

func TestBtwAnswersDuringATurnWithoutTouchingTheSession(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	var asked []string
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		return &btwRunner{model: model, mu: &mu, asked: &asked, turn: func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
			if msg == "slow" {
				<-release
			}
			return "done: " + msg, nil
		}}, nil
	}
	defer close(release)
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"first"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	if code, _ := post(t, url+"/v1/sessions/"+id+"/messages", `{"text":"slow"}`); code != 202 {
		t.Fatalf("message: %d", code)
	}
	waitStatus(t, sv, id, StatusWorking)
	before := len(kinds(t, sv, id))

	res := do(t, "POST", url+"/v1/sessions/"+id+"/btw", `{"question":"how do I run the tests?","wait":true}`, auth)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("btw: %d %s", res.StatusCode, b)
	}
	var a BtwAnswer
	if err := json.Unmarshal(b, &a); err != nil || a.Answer != "the tests run with go test" || a.Question != "how do I run the tests?" || a.ID == "" {
		t.Fatalf("answer: %s (%v)", b, err)
	}
	if a.CostUSD == nil || *a.CostUSD != 0.002 {
		t.Errorf("cost not reported: %+v", a)
	}
	mu.Lock()
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "|") || !strings.Contains(asked[0], "how do I run the tests?") || !strings.Contains(asked[0], "done: first") || !strings.Contains(asked[0], "slow") {
		t.Errorf("side prompt: %q", asked)
	}
	mu.Unlock()
	if s, _ := sv.session(id); s.Status != StatusWorking {
		t.Errorf("the turn was interrupted: %s", s.Status)
	}
	after := kinds(t, sv, id)
	for _, k := range after[before:] {
		if k != KindSessionUsage {
			t.Errorf("btw added a %s event to the session", k)
		}
	}
	if s, _ := sv.session(id); s.Usage == nil || s.Usage.Output < 40 {
		t.Errorf("btw cost not in the session usage: %+v", s.Usage)
	}
	sv.mu.Lock()
	for _, x := range sv.sessions[id].history {
		if strings.Contains(x.Text, "run the tests") || strings.Contains(x.Text, "go test") {
			t.Errorf("btw reached the history: %+v", x)
		}
	}
	sv.mu.Unlock()
}

// A side question mid-turn sees what the agent has written so far, not only the request.
func TestBtwSeesTheTurnInProgress(t *testing.T) {
	release, wrote := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var asked []string
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		return &btwRunner{model: model, mu: &mu, asked: &asked, turn: func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
			e.Text("Oriel climbed the stairs ")
			e.Text("and found a green bottle.")
			close(wrote)
			<-release
			return "the whole story", nil
		}}, nil
	}
	defer close(release)
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"write a story"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	<-wrote
	if _, err := sv.Btw(id, "what is it writing?", nil, true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !strings.Contains(asked[0], "Oriel climbed the stairs and found a green bottle.") {
		t.Fatalf("the reply so far is not in the snapshot: %q", asked)
	}
}

func TestBtwPublishesOnTheLiveChannel(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		return &btwRunner{model: model, mu: &mu, asked: &asked, turn: func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil }}, nil
	}
	code, m := post(t, url+"/v1/sessions", `{"agent":"codex","dir":"`+t.TempDir()+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start: %d", code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	seq := sv.Hub().Seq(TopicBtw)
	code, r := post(t, url+"/v1/sessions/"+id+"/btw", `{"question":"what changed?"}`)
	if code != 202 || r["id"] == "" {
		t.Fatalf("btw: %d %v", code, r)
	}
	deadline := time.Now().Add(10 * time.Second)
	for sv.Hub().Seq(TopicBtw) == seq && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sv.Hub().Seq(TopicBtw) == seq {
		t.Fatal("no answer on the btw topic")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "|") {
		t.Errorf("btw.model defaults to the session's model: %q", asked)
	}
}

func TestBtwRejectsEmptyAndUnknown(t *testing.T) {
	_, url, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "", nil })
	if code, _ := post(t, url+"/v1/sessions/nope/btw", `{"question":"x"}`); code != 404 {
		t.Errorf("unknown session: %d", code)
	}
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`"}`)
	if code != 201 {
		t.Fatal(code)
	}
	if code, _ := post(t, url+"/v1/sessions/"+m["id"].(string)+"/btw", `{"question":"  "}`); code != 400 {
		t.Errorf("empty question: %d", code)
	}
}

func TestBtwModel(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	for _, c := range []struct{ agent, model, wantAgent, wantModel string }{
		{"claude", "opus", "claude", "haiku"},
		{"codex", "gpt-5", "codex", "gpt-5"},
		{"api:anthropic/claude-opus-4-5", "", "api:anthropic/claude-opus-4-5", ""},
		{"acp:claude", "", "acp:claude", "haiku"},
		{"api:openai/gpt-5", "", "api:openai/gpt-5", ""},
	} {
		a, m := btwTarget(c.agent, c.model, "")
		if a != c.wantAgent || m != c.wantModel {
			t.Errorf("%s/%s: got %s/%s", c.agent, c.model, a, m)
		}
	}
}

func TestDigestRunsOnTheRostersCheapModel(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	os.WriteFile(f, []byte(`{"models":{"codex":{"cheap":"old-mini"}},"roster":{"models":[
 {"id":"codex:openai/gpt-5","tier":"strong","roles":["build"]},{"id":"codex:openai/gpt-mini","tier":"cheap","roles":["explore"]},
 {"id":"claude:mygw/small","tier":"cheap","roles":["explore"]},{"id":"opencode:deepseek/chat","tier":"cheap","roles":["explore"]},
 {"id":"api:deepseek/k-small","tier":"cheap","roles":["explore"]}]}}`), 0o600)
	for _, c := range []struct{ agent, provider, want string }{
		{"codex", "", "codex:gpt-mini"}, {"claude", "", "claude:haiku"}, {"claude", "mygw", "mygw:small"},
		{"opencode", "", "opencode:deepseek/chat"}, {"api:deepseek/k-large", "", "api:deepseek/k-small"}, {"pi", "", "pi:big"},
	} {
		e := digestEntry(Session{Agent: c.agent, Model: "big", Provider: c.provider})
		if strings.HasPrefix(c.agent, "api:") {
			e.Model = ""
		}
		if e.String() != c.want {
			t.Errorf("%s through %q = %s, want %s", c.agent, c.provider, e, c.want)
		}
	}
}

func TestBtwClaudeRunsWithoutTools(t *testing.T) {
	t.Parallel()
	r := &cliRunner{agent: "claude", readonly: true, noTools: true}
	env := strings.Join(r.turnEnv(""), "\n")
	if !strings.Contains(env, "--tools ''") || strings.Contains(env, "--append-system-prompt") {
		t.Errorf("claude side question env: %s", env)
	}
	if _, err := (&cliRunner{agent: "gemini"}).Side(context.Background(), "q", quietEmit{}); err == nil {
		t.Error("an agent without a one-shot path should refuse")
	}
}

func TestBtwPick(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ setting, agent, model, wantAgent, wantModel string }{
		{"", "claude", "opus", "claude", "opus"},
		{"session", "claude", "opus", "claude", "opus"},
		{"session", "api:anthropic/claude-opus-4-5", "", "api:anthropic/claude-opus-4-5", ""},
		{"claude:haiku", "codex", "gpt-5", "claude", "haiku"},
		{"opencode:deepseek/deepseek-chat", "claude", "opus", "opencode", "deepseek/deepseek-chat"},
		{"api:openai/gpt-5-mini", "claude", "opus", "api:openai/gpt-5-mini", ""},
		{"codex", "claude", "opus", "codex", ""},
	} {
		a, m := btwPick(c.setting, c.agent, c.model)
		if a != c.wantAgent || m != c.wantModel {
			t.Errorf("%q on %s/%s: got %s/%s", c.setting, c.agent, c.model, a, m)
		}
	}
}

func TestBtwFollowUpKeepsTheThread(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	sv, url, _ := sessionTest(t, nil)
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		return &btwRunner{model: agent + ":" + model, mu: &mu, asked: &asked, turn: func(context.Context, string, []Exchange, Emit) (string, error) { return "done: first", nil }}, nil
	}
	code, m := post(t, url+"/v1/sessions", `{"agent":"codex","model":"gpt-5","dir":"`+t.TempDir()+`","message":"first"}`)
	if code != 201 {
		t.Fatalf("start: %d", code)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	body := `{"question":"explain that","wait":true,"thread":[{"question":"what did we talk about?","answer":"the login bug"}]}`
	res := do(t, "POST", url+"/v1/sessions/"+id+"/btw", body, auth)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	var a BtwAnswer
	if res.StatusCode != 200 || json.Unmarshal(b, &a) != nil || a.Model != "gpt-5" {
		t.Fatalf("btw: %d %s", res.StatusCode, b)
	}
	mu.Lock()
	p := asked[0]
	mu.Unlock()
	if !strings.HasPrefix(p, "codex:gpt-5|") || !strings.Contains(p, "done: first") {
		t.Errorf("the session model and snapshot: %q", p)
	}
	q, x, n := strings.Index(p, "what did we talk about?"), strings.Index(p, "the login bug"), strings.Index(p, "explain that")
	if q < 0 || x < q || n < x {
		t.Errorf("the thread comes before the new question: %q", p)
	}
}

// TestAppendTailMatchesTailBytes checks the reused-buffer tail against tailBytes over random chunks
// of ASCII and multi-byte text, cut at every size around the limit.
func TestAppendTailMatchesTailBytes(t *testing.T) {
	alphabet := []string{"a", "b", " ", "é", "漢", "😀", "\n"}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, n := range []int{1, 2, 3, 7, 64, btwPartial} {
		var want string
		var got []byte
		for range 400 {
			var chunk strings.Builder
			for range rng.IntN(3*n/2 + 1) {
				chunk.WriteString(alphabet[rng.IntN(len(alphabet))])
			}
			c := chunk.String()
			want = tailBytes(want+c, n)
			got = appendTail(got, c, n)
			if string(got) != want {
				t.Fatalf("n=%d after %q: got %q want %q", n, c, got, want)
			}
		}
	}
}

// TestEmitterPartialKeepsTheReplyTail checks that a streamed reply's partial (what /btw reads)
// is the last btwPartial bytes of everything streamed so far, and empties at a turn's reset.
func TestEmitterPartialKeepsTheReplyTail(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := &live{s: Session{ID: "p1", Dir: t.TempDir(), Status: StatusWorking}}
	sv.mu.Lock()
	sv.sessions["p1"] = l
	sv.mu.Unlock()
	e := &emitter{sv: sv, id: "p1", l: l}
	var all string
	for i := range 300 {
		c := strings.Repeat("reply words ", i%7+1) + "é"
		all += c
		e.Text(c)
		if got, want := l.partialText(), tailBytes(all, btwPartial); got != want {
			t.Fatalf("after chunk %d: partial %d bytes, want %d", i, len(got), len(want))
		}
	}
	l.resetPartial()
	if got := l.partialText(); got != "" {
		t.Fatalf("after reset: %q", got)
	}
}
