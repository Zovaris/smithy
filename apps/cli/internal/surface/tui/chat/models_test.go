package chat

import (
	"context"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
)

type fakeModels struct {
	*fakeSetup
	asked    []string
	refresh  int
	catalogs map[string][]models.Model
}

func (f *fakeModels) Models(_ context.Context, agent string, refresh bool) (models.List, error) {
	f.asked = append(f.asked, agent)
	if refresh {
		f.refresh++
	}
	if f.catalogs != nil {
		return models.List{Agent: agent, Models: f.catalogs[agent]}, nil
	}
	p := 1.5
	return models.List{Agent: agent, Source: "test", Models: []models.Model{
		{ID: "opencode/big-pickle", Name: "Big Pickle", Default: true, ContextWindow: 245000},
		{ID: "opencode/beam-free", Name: "Beam Free", InPerM: &p, OutPerM: &p},
		{ID: "anthropic/claude-x", Name: "Claude X"},
	}}, nil
}

func modelsScene() (*fakeModels, chatView) {
	f := &fakeModels{fakeSetup: firstRunSetup()}
	f.s.Chosen = true
	m := newChatScene()
	m.pending = nil
	m.setup = f
	return f, run(m, m.loadSetup(true))
}

func TestModelListFromTheAgent(t *testing.T) {
	limits.Fake(t, limits.TestCatalog)
	f, m := modelsScene()

	m2, cmd := m.modelCommand("")
	m = run(m2.(chatView), cmd)
	out := screen(m)
	for _, want := range []string{"Model for claude", "agent default", "opencode/big-pickle", "Beam Free", "$1.50", "245.0K window", "window unknown", "200.0K window"} {
		if !strings.Contains(out, want) {
			t.Fatalf("model list lacks %q:\n%s", want, out)
		}
	}
	if len(f.asked) == 0 || f.asked[0] != "claude" {
		t.Fatalf("asked %v", f.asked)
	}
	sendKey(typeIn(m, "beam"), ckey("enter"))
	if f.set[len(f.set)-1] != "claude|opencode/beam-free" {
		t.Fatalf("filter then enter picks the match: %v", f.set)
	}
}

func TestModelListSaysWhatAnAliasRuns(t *testing.T) {
	t.Parallel()
	f, m := modelsScene()
	f.catalogs = map[string][]models.Model{"claude": {{ID: "opus", Name: "Opus (latest)", Alias: "claude-opus-5-5"}, {ID: "claude-opus-5-5", Name: "Claude Opus 5.5"}}}
	m2, cmd := m.modelCommand("")
	m = run(m2.(chatView), cmd)
	if out := screen(m); !strings.Contains(out, "alias → claude-opus-5-5") || !strings.Contains(out, "Claude Opus 5.5") {
		t.Fatalf("model list:\n%s", out)
	}
}

func TestModelListDefaultRowAndOther(t *testing.T) {
	t.Parallel()
	f, m := modelsScene()
	m2, cmd := m.modelCommand("")
	m = run(m2.(chatView), cmd)
	m = sendKey(m, ckey("enter"))
	if f.set[len(f.set)-1] != "claude|" {
		t.Fatalf("the first row is the agent default: %v", f.set)
	}
	m2, cmd = m.modelCommand("")
	m = run(m2.(chatView), cmd)
	m = typeIn(m, "my-own-model")
	if !strings.Contains(screen(m), "Other") {
		t.Fatalf("no match offers Other:\n%s", screen(m))
	}
	sendKey(m, ckey("enter"))
	if f.set[len(f.set)-1] != "claude|my-own-model" {
		t.Fatalf("Other uses the typed name: %v", f.set)
	}
}

func TestModelListRefresh(t *testing.T) {
	t.Parallel()
	f, m := modelsScene()
	m2, cmd := m.modelCommand("")
	m = run(m2.(chatView), cmd)
	sendKey(m, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if f.refresh != len(m.modelAgents) {
		t.Fatalf("ctrl+r refreshes: %d", f.refresh)
	}
}

func TestCtrlLEnterOpensModelsForCLI(t *testing.T) {
	f, m := modelsScene()
	m = sendKey(m, tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	m = sendKey(m, ckey("enter"))
	if m.setupStep != stepModel || !strings.Contains(screen(m), "agent default") {
		t.Fatalf("ctrl+l enter on a CLI shows its models:\n%s", screen(m))
	}
	_ = f
}

func TestModelPickerExplainsCatalogFailureAndAcceptsManualID(t *testing.T) {
	t.Parallel()
	f, m := modelsScene()
	m.width = 112
	m.askModel("grok")
	m = sendKey(m, modelsLoadedMsg{request: m.modelRequest, agent: "grok", l: models.List{Error: "probe failed"}})
	out := screen(m)
	for _, want := range []string{"Type a model ID", "Could not load models", "probe failed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "0 models from") {
		t.Fatalf("misleading catalog status:\n%s", out)
	}
	sendKey(typeIn(m, "my-model"), ckey("enter"))
	if got := f.set[len(f.set)-1]; got != "grok|my-model" {
		t.Fatalf("manual model: %q", got)
	}
}
