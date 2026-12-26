package daemon

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// withModels gives sv agents and the models they report.
func withModels(sv *Server) {
	sv.Ready = func() []agents.Ready {
		return []agents.Ready{{Name: "claude", Kind: "cli", Ready: true}, {Name: "opencode", Kind: "cli", Ready: true}, {Name: "api:openrouter", Kind: "api", Ready: true}, {Name: "codex", Kind: "cli"}}
	}
	lists := map[string][]models.Model{
		"claude": {{ID: "default", Default: true}, {ID: "opus", Name: "Opus (latest)", Alias: "claude-opus-5-6"}, {ID: "claude-opus-5-6", Name: "Claude Opus 5.6"}, {ID: "claude-opus-5-1", Name: "Claude Opus 5.1"},
			{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5"}, {ID: "claude-opus-5-6[1m]", Name: "Opus 5.6 long"}},
		"opencode":       {{ID: "deepseek/deepseek-v4.1-flash"}, {ID: "deepseek/deepseek-v4.1-flash-lite"}, {ID: "deepseek/deepseek-v4-pro"}, {ID: "anthropic/claude-opus-5-6"}, {ID: "zen/kimi-k3"}, {ID: "moonshot/kimi-k3"}},
		"api:openrouter": {{ID: "openai/gpt-5-luna", Name: "GPT-5 Luna"}, {ID: "openai/gpt-5-luna:free"}},
	}
	sv.Models = func(_ context.Context, agent string, _ bool) models.List {
		return models.List{Agent: agent, Models: lists[agent]}
	}
}

func TestTheModelAPersonMeans(t *testing.T) {
	sv := &Server{}
	withModels(sv)
	for _, c := range []struct{ agent, model, effort, prefer, want, note string }{
		{"OpenCode", "DeepSeek Flash 4.1", "max", "claude", "opencode:deepseek/deepseek-v4.1-flash", "keeps its own instead of max"},
		{"", "Opus 5.6", "", "claude", "claude:claude-opus-5-6", ""},
		{"claude code", "opus", "max", "", "claude:opus#medium", "Effort max is above what smithy allows, so it uses medium."},
		{"Claude", "haiku v5.5", "low", "", "claude:claude-haiku-5-5#low", ""},
		{"", "Opus 5.6", "", "opencode", "opencode:anthropic/claude-opus-5-6", ""},
		{"OpenRouter", "GPT Luna 5.0", "", "claude", "api:openrouter/openai/gpt-5-luna", ""},
		{"moonshot", "Kimi K3", "", "", "opencode:moonshot/kimi-k3", ""},
		{"OpenCode CLI", "", "", "", "opencode", ""},
	} {
		f := sv.findModel(t.Context(), api.ModelReq{Agent: c.agent, Model: c.model, Effort: c.effort}, c.prefer)
		if f.Pick == nil || f.Pick.String() != c.want || !strings.Contains(f.Note, c.note) || c.note == "" && f.Note != "" {
			t.Errorf("%s %s = %+v %q, want %s", c.agent, c.model, f.Pick, f.Say+f.Note, c.want)
		}
	}
	for _, c := range []struct{ agent, model, say string }{
		{"", "Kimi K3", "can be 2 models here: OpenCode zen/kimi-k3, OpenCode moonshot/kimi-k3."},
		{"", "Opus 5.6", "can be 2 models here"},
		{"OpenCode", "DeepSeek Flash 9", "No model here is called \"OpenCode DeepSeek Flash 9\". The closest: OpenCode deepseek/deepseek-v4.1-flash,"},
		{"", "Llama", "No agent on this machine has a model like"},
		{"Codex", "Opus", "Codex is not ready on this machine. Ready: Claude Code, OpenCode, OpenRouter API."},
		{"Wizard", "Opus", "No agent on this machine has a model like"},
		{"", "", "No model was named."},
	} {
		if f := sv.findModel(t.Context(), api.ModelReq{Agent: c.agent, Model: c.model}, ""); f.Pick != nil || !strings.Contains(f.Say, c.say) {
			t.Errorf("%s %s = %+v %q, want %q", c.agent, c.model, f.Pick, f.Say, c.say)
		}
	}
	none := &Server{Ready: func() []agents.Ready { return nil }}
	if f := none.findModel(t.Context(), api.ModelReq{Model: "opus"}, ""); f.Say != "No agent is ready on this machine." {
		t.Errorf("%+v", f)
	}
}

// naming is a runner whose session calls the tool model when it hears "use".
type naming struct {
	fakeRunner
	key string
}

func (n *naming) SetBus(_, key string) { n.key = key }

type turn struct {
	agent, model, msg string
	hist              []Exchange
}

// namers makes every session of sv one that calls the tool with q on a message with "use"; it gives the
// turns so far and what the tool said last.
func namers(sv *Server, q *api.ModelReq) (turns func() []turn, said func() string) {
	var mu sync.Mutex
	var got []turn
	var last string
	sv.Runners = func(agent, model, _, _ string) (Runner, error) {
		n := &naming{}
		n.fn = func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) {
			mu.Lock()
			got = append(got, turn{agent, model, msg, slices.Clone(h)})
			mu.Unlock()
			if strings.HasPrefix(msg, "use") {
				s, err := sv.NameModel(ctx, n.key, *q)
				if err != nil {
					s = "error: " + err.Error()
				}
				mu.Lock()
				last = s
				mu.Unlock()
			}
			e.Text("answer to " + msg[:min(len(msg), 9)])
			return "ok " + msg, nil
		}
		return n, nil
	}
	return func() []turn { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }, func() string { mu.Lock(); defer mu.Unlock(); return last }
}

func modelChat(t *testing.T, q *api.ModelReq) (*Server, *chat, func() []turn, func() string) {
	withLinear(t, map[string]string{"session.agent": "claude"})
	sv, c := talkServer(t)
	withModels(sv)
	turns, said := namers(sv, q)
	return sv, c, turns, said
}

// The conversation goes on in the same thread with the model that was named, from the next answer on, and
// the new agent knows what was said.
func TestAConversationGoesOnWithANamedModel(t *testing.T) {
	q := &api.ModelReq{Agent: "OpenCode", Model: "deepseek flash 4.1", Effort: "max", Scope: "conversation"}
	sv, c, turns, said := modelChat(t, q)
	c.say("1", "", "use it")
	c.see("t1", "answer to use it")
	c.see("t1", "This conversation now runs on OpenCode with deepseek/deepseek-v4.1-flash.")
	if s := said(); !strings.Contains(s, "After this answer") || !strings.Contains(s, "keeps its own instead of max") {
		t.Fatalf("the session was told %q", s)
	}
	c.say("2", "t1", "go on")
	eventually(t, "the next turn", func() bool { return len(turns()) == 2 })
	got := turns()
	if got[0].agent != "claude" || got[1].agent != "opencode" || got[1].model != "deepseek/deepseek-v4.1-flash" || len(got[1].hist) != 2 || got[1].hist[0].Text != "use it" {
		t.Fatalf("%+v", got)
	}
	if a, m := sv.Defaults(); a != "claude" || m != "" {
		t.Errorf("one conversation changed the default: %s %s", a, m)
	}
	ss := sv.Sessions()
	if len(ss) != 1 || ss[0].Agent != "opencode" {
		t.Fatalf("%+v", ss)
	}
	c.see("t1", "answer to go on")
}

func TestAnUnclearModelChangesNothing(t *testing.T) {
	q := &api.ModelReq{Model: "Kimi K3", Scope: "conversation"}
	sv, c, turns, said := modelChat(t, q)
	c.say("1", "", "use kimi")
	c.see("t1", "answer to use kimi")
	if s := said(); !strings.Contains(s, "zen/kimi-k3") || !strings.Contains(s, "Ask the person") {
		t.Fatalf("%q", s)
	}
	c.say("2", "t1", "hm")
	eventually(t, "the next turn", func() bool { return len(turns()) == 2 })
	if turns()[1].agent != "claude" || sv.Sessions()[0].Agent != "claude" {
		t.Errorf("%+v", turns()[1])
	}
}

// Only the session of a chat thread has the tool: a child it starts and a session of another client don't.
func TestNoOtherSessionNamesAModel(t *testing.T) {
	sv, _, _ := setupTest(t)
	withModels(sv)
	s, err := sv.StartSession("claude", t.TempDir(), "", "me")
	if err != nil {
		t.Fatal(err)
	}
	q := api.ModelReq{Model: "opus", Scope: "conversation"}
	if _, err := sv.NameModel(t.Context(), sv.BusKey(s.ID), q); err == nil || !strings.Contains(err.Error(), "only the session of a chat thread") {
		t.Errorf("%v", err)
	}
	if _, err := sv.NameModel(t.Context(), "nope", q); err == nil {
		t.Error("an unknown key")
	}
	has := func(r *cliRunner) bool {
		r.SetBus("s-1", "k")
		return envValue(r.env(), agents.ChatEnv) != ""
	}
	if !has(&cliRunner{agent: "claude", instr: "chat"}) || has(&cliRunner{agent: "claude"}) || has(&cliRunner{agent: "claude", instr: "chat", readonly: true}) {
		t.Error("only a chat's own turns get the tool")
	}
}

// The default takes a person's button; then new chats and every build use it.
func TestAPersonMakesAModelTheDefault(t *testing.T) {
	q := &api.ModelReq{Model: "Opus 5.6", Effort: "low", Scope: "default"}
	_, c, turns, _ := modelChat(t, q)
	c.say("1", "", "use opus from now on")
	p := c.see("t1", "Use Claude Code with claude-opus-5-6, low effort from now on?")
	if _, ok := auto.DefaultPick(); ok {
		t.Fatal("changed before the yes")
	}
	c.press(p, useModel, "5")
	c.see("t1", "New conversations and builds use Claude Code with claude-opus-5-6, low effort.")
	if d, _ := auto.DefaultPick(); d.String() != "claude:claude-opus-5-6#low" || config.Get("agent.effort", "") != "low" {
		t.Errorf("builds use %+v", d)
	}
	c.say("2", "", "hello")
	eventually(t, "the new conversation", func() bool { return len(turns()) == 2 })
	if x := turns()[1]; x.agent != "claude" || x.model != "claude-opus-5-6" {
		t.Errorf("%+v", x)
	}
}

func TestTheModelOfAConversationSurvivesARestart(t *testing.T) {
	q := &api.ModelReq{Model: "Opus 5.6", Scope: "conversation"}
	sv, c, _, _ := modelChat(t, q)
	c.say("1", "", "use opus")
	c.see("t1", "now runs on Claude Code")
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range again.sessions {
		if l.s.Model != "claude-opus-5-6" {
			t.Errorf("%+v", l.s)
		}
	}
}
