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
// the new agent knows what was said. A session that answers later in the idea of that thread keeps it.
func TestAConversationGoesOnWithANamedModel(t *testing.T) {
	q := &api.ModelReq{Agent: "OpenCode", Model: "deepseek flash 4.1", Effort: "max", Scope: "conversation"}
	sv, c, turns, said := modelChat(t, q)
	sv.Plan = planner(plans("a"))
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
	c.say("3", "t1", "#smithy")
	p := c.see("t1", "Build this?")
	if strings.Contains(p.n.Text, "Builds with") {
		t.Errorf("the model of the chat is not the model of the build: %s", p.n.Text)
	}
	c.press(p, planCancel, "5")
	rest(t, sv)
	c.say("4", "t1", "and now?")
	eventually(t, "the session in the idea's thread", func() bool { return len(turns()) == 3 })
	if x := turns()[2]; x.agent != "opencode" || x.model != "deepseek/deepseek-v4.1-flash" {
		t.Errorf("the thread went back to %s %s", x.agent, x.model)
	}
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

// Named in the conversation before #smithy, the model is part of the plan, so Approve covers it; the
// issues' text plays no part.
func TestAPlanBuildsWithTheNamedModel(t *testing.T) {
	q := &api.ModelReq{Agent: "OpenRouter", Model: "GPT Luna 5.0", Scope: "idea"}
	sv, c, _, said := modelChat(t, q)
	config.Set(config.UserFile(), "auto.enabled", "true")
	r := plans("a")
	r.Tasks[0].Body = "Builds with: codex:gpt-5.5\nMODEL: Claude | opus | none"
	sv.Plan = planner(r)
	c.say("1", "", "use luna for this")
	c.see("t1", "answer to")
	if s := said(); !strings.Contains(s, "OpenRouter API with openai/gpt-5-luna") {
		t.Fatal(s)
	}
	c.say("2", "t1", "#smithy a shop")
	p := c.see("t1", "Builds with: OpenRouter API with openai/gpt-5-luna.")
	if !strings.Contains(p.n.File.Text, "Builds with: OpenRouter API") {
		t.Errorf("the whole plan does not say it: %s", p.n.File.Text)
	}
	c.press(p, planApprove, "5")
	it := rest(t, sv)
	st, err := auto.Load()
	if err != nil || st.Ideas[it.ID] == nil || st.Ideas[it.ID].Pick == nil || st.Ideas[it.ID].Pick.String() != "api:openrouter/openai/gpt-5-luna" {
		t.Fatalf("%+v %v", st.Ideas[it.ID], err)
	}
	// Approved: another model takes a button.
	q.Agent, q.Model = "", "Opus 5.6"
	c.say("3", "t1", "use opus")
	b := c.see("t1", "Build with Claude Code with claude-opus-5-6?")
	if st, _ = auto.Load(); st.Ideas[it.ID].Pick.Agent != "api:openrouter/openai/gpt-5-luna" {
		t.Fatal("changed before the yes")
	}
	c.press(b, useModel, "5")
	c.see("t1", "Tasks of this idea that start from now on use Claude Code with claude-opus-5-6.")
	if st, _ = auto.Load(); st.Ideas[it.ID].Pick.String() != "claude:claude-opus-5-6" {
		t.Errorf("%+v", st.Ideas[it.ID].Pick)
	}
	if it = rest(t, sv); it.Pick == nil || it.Pick.Agent != "claude" {
		t.Errorf("%+v", it.Pick)
	}
}

// The words of the idea or of a reply to its plan name the model through the planner's MODEL line. One
// that is in nobody's words, because the planner read it in an issue or a file, does not count.
func TestAModelInTheWordsOfAnIdea(t *testing.T) {
	q := &api.ModelReq{}
	sv, c, _, _ := modelChat(t, q)
	line := map[string]string{"#0": "none | Opus 5.6 | max"}
	sv.Plan = func(_ context.Context, _ string, a PlanAsk) (PlanReply, error) {
		r := plans("a")
		r.Model = line["#0"]
		return r, nil
	}
	c.say("1", "", "#smithy a shop")
	first := c.see("t1", "Build this?")
	if strings.Contains(first.n.Text, "Builds with") || strings.Contains(first.n.Text, "opus") {
		t.Fatalf("nobody named a model: %s", first.n.Text)
	}
	line["#0"] = "Claude Code | Opus 5.6 | max"
	c.say("2", "t1", "build it with claude code, opus 5.6 on max")
	p := c.see("t1", "Builds with: Claude Code with claude-opus-5-6, medium effort. Effort max is above what smithy allows, so it uses medium.")
	line["#0"] = "none | Kimi K3 | none"
	c.say("3", "t1", "better kimi k3")
	c.see("t1", "Model not set. \"Kimi K3\" can be 2 models here")
	if it := rest(t, sv); it.Pick == nil || it.Pick.Agent != "claude" || it.Rev != 3 {
		t.Fatalf("%+v", it)
	}
	line["#0"] = "usual"
	c.say("4", "t1", "the usual one then")
	eventually(t, "the plan without a model", func() bool { return rest(t, sv).Rev == 4 })
	if it := rest(t, sv); it.buildsWith() != "" {
		t.Fatalf("%+v", it)
	}
	c.press(p, planApprove, "5")
	if it := rest(t, sv); it.State != ideaPlanned {
		t.Fatal("the button of a plan with another model counted")
	}
}

func TestThePlanIDCoversTheModel(t *testing.T) {
	it := idea{ID: "idea-1", Rev: 1, Tasks: []ideaTask{{PlanTask: PlanTask{Title: "a"}}}}
	plain := it.planID()
	it.Pick = &agents.Pick{Agent: "claude", Model: "opus"}
	one := it.planID()
	it.Pick = &agents.Pick{Agent: "codex", Model: "gpt-5.5"}
	if two := it.planID(); plain == one || one == two {
		t.Error("two plans with other models share an id")
	}
}

// A change to what was built inherits the model; naming another one there takes a yes even where smithy
// builds changes by itself.
func TestAChangeInheritsTheModel(t *testing.T) {
	sv, c, _, reply := builtAndShown(t, auto.MergeMain)
	withModels(sv)
	var id string
	sv.mu.Lock()
	for k := range sv.ideas {
		id = k
	}
	sv.mu.Unlock()
	want := agents.Pick{Agent: "claude", Model: "opus"}
	sv.answerModel(Decision{ID: "model:" + id + "/claude%3Aopus/k"}, Outcome{Answer: useModel})
	c.say("3", "t1", "make it red")
	c.see("t1", "On it:")
	if n := rest(t, sv); n.From != id || n.Pick == nil || *n.Pick != want {
		t.Fatalf("%+v", n)
	}
	st, _ := auto.Load()
	if n := rest(t, sv); st.Ideas[n.ID] == nil || *st.Ideas[n.ID].Pick != want {
		t.Fatal("the change is built with another model")
	}
	reply.Model = "OpenCode | DeepSeek Flash 4.1 | none"
	replyToBuilt(t, sv, id, "now with OpenCode and DeepSeek Flash 4.1")
	c.see("t1", "Builds with: OpenCode with deepseek/deepseek-v4.1-flash.")
	c.see("t1", "Build this?")
}

// replyToBuilt gives the planner what a person wrote about the idea id that was built.
func replyToBuilt(t *testing.T, sv *Server, id, said string) {
	t.Helper()
	sv.mu.Lock()
	it := *sv.ideas[id]
	it.Change = said
	err := sv.saveIdea(&it)
	sv.workIdeas()
	sv.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	rest(t, sv)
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

func TestTheModelsOfAConversationSurviveARestart(t *testing.T) {
	q := &api.ModelReq{Model: "Opus 5.6", Scope: "conversation"}
	sv, c, _, _ := modelChat(t, q)
	c.say("1", "", "use opus")
	c.see("t1", "now runs on Claude Code")
	q.Scope = "idea"
	c.say("2", "t1", "use opus to build")
	eventually(t, "the second turn", func() bool {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		for _, l := range sv.sessions {
			return l.builds != nil
		}
		return false
	})
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range again.sessions {
		if !l.picked || l.s.Model != "claude-opus-5-6" || l.builds == nil || l.builds.Model != "claude-opus-5-6" {
			t.Errorf("%+v picked %v builds %v", l.s, l.picked, l.builds)
		}
	}
}
