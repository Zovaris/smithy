package chat

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestConfigTabsSplitTheSettings(t *testing.T) {
	t.Parallel()
	m := configChat(knownRows()...)
	out := ansi.Strip(screen(m))
	for _, g := range []string{"You", "Appearance", "Agent", "Models", "Notify", "Advanced"} {
		if !strings.Contains(out, g) {
			t.Fatalf("tab %q missing:\n%s", g, out)
		}
	}
	if got := cfgTabName(m); got != "You" {
		t.Fatalf("opens on %q", got)
	}
	for _, r := range m.configRows() {
		if g := rowGroup(r); g != "You" {
			t.Fatalf("%s (%s) listed on You", r.Key, g)
		}
	}
	m = cpress(m, ckey("tab"))
	if got := cfgTabName(m); got != "Appearance" {
		t.Fatalf("tab moves to %q", got)
	}
	m = cpress(cpress(m, ckey("tab")), ckey("shift+tab"))
	if got := cfgTabName(m); got != "Appearance" {
		t.Fatalf("shift+tab moves back, at %q", got)
	}
	m = cfgOnTab(t, m, "Models")
	keys := []string{}
	for _, r := range m.configRows() {
		keys = append(keys, r.Key)
	}
	for _, k := range []string{"roles.main", "roles.btw", "session.model", "btw.model"} {
		if !slices.Contains(keys, k) {
			t.Fatalf("Models lacks %s: %v", k, keys)
		}
	}
	if s := ansi.Strip(screen(m)); strings.Contains(s, "Other") {
		t.Fatalf("no Other heading:\n%s", s)
	}
	m = typeIn(m, "telegram")
	for _, r := range m.configRows() {
		if !strings.Contains(strings.ToLower(configLabel(r.Key)+r.Key+r.Meaning), "telegram") {
			t.Fatalf("a search spans every tab, got %s", r.Key)
		}
	}
	if len(m.configRows()) < 3 {
		t.Fatal("a search finds rows on other tabs")
	}
}

func TestConfigEveryFixedSetIsAPicker(t *testing.T) {
	t.Parallel()
	for _, r := range knownRows() {
		if strings.HasPrefix(r.Key, "roles.") {
			continue
		}
		e := editorFor(r)
		if e.kind == "text" && slices.Contains([]string{"session.agent", "auto.agent", "session.model", "btw.model", "warden.worker_model", "kit.mcp", "auto.merge", "tasks.commit"}, r.Key) {
			t.Errorf("%s is free text", r.Key)
		}
	}
}

func TestScrollKeepsContextBelowTheCursor(t *testing.T) {
	t.Parallel()
	for sel := range 40 {
		s := scrollStart(sel, 40, 10)
		if sel < s || sel >= s+10 {
			t.Fatalf("sel %d off screen at %d", sel, s)
		}
		if below := s + 10 - 1 - sel; below < 3 && s+10 < 40 {
			t.Fatalf("sel %d: only %d rows below", sel, below)
		}
	}
	if scrollStart(39, 40, 10) != 30 || scrollStart(0, 40, 10) != 0 || scrollStart(3, 5, 10) != 0 {
		t.Fatal("clamps at the ends")
	}
}

func TestConfigChainPicksFromTheModelList(t *testing.T) {
	t.Parallel()
	f, m := modelsScene()
	m.width, m.height = 140, 40
	sf := &fakeSettings{}
	m.cfg, m.overlay, m.pal, m.palSet = sf, overlayConfig, palette{}, knownRows()
	m = cfgOnTab(t, m, "Models")
	m = selectKey(t, m, "roles.main")
	m = cpress(m, ckey("enter"))
	if m.cfgEd == nil || m.cfgEd.kind != "chain" {
		t.Fatalf("enter opens the chain: %+v", m.cfgEd)
	}
	if !strings.Contains(ansi.Strip(screen(m)), "add a model") {
		t.Fatalf("the chain offers an add row:\n%s", screen(m))
	}
	m.cfgEd.sel = len(m.cfgEd.opts)
	m2, cmd := m.configKey(ckey("enter"))
	m = run(m2.(chatView), cmd)
	if m.overlay != overlayPicker || m.modelTo == nil || len(f.asked) == 0 {
		t.Fatalf("enter on add opens the model picker: overlay %v target %v asked %v", m.overlay, m.modelTo, f.asked)
	}
	if s := ansi.Strip(screen(m)); !strings.Contains(s, "session") || !strings.Contains(s, "big-pickle") {
		t.Fatalf("picker lists session and the models:\n%s", s)
	}
	m = typeIn(m, "beam")
	m = sendKey(m, ckey("enter"))
	if m.overlay != overlayConfig || m.cfgEd == nil {
		t.Fatalf("picking returns to the chain: %v %+v", m.overlay, m.cfgEd)
	}
	want := m.modelAgents[0] + ":opencode/beam-free"
	if !slices.Contains(m.cfgEd.opts, want) {
		t.Fatalf("chain %v lacks %s", m.cfgEd.opts, want)
	}
	m = sendKey(m, ckey("enter"))
	if len(sf.set) == 0 || sf.set[len(sf.set)-1] != [2]string{"roles.main", want} {
		t.Fatalf("enter saves the chain: %v", sf.set)
	}
}

func TestConfigSessionModelOpensThePicker(t *testing.T) {
	t.Parallel()
	_, m := modelsScene()
	m.width, m.height = 140, 40
	sf := &fakeSettings{}
	m.cfg, m.overlay, m.pal, m.palSet = sf, overlayConfig, palette{}, knownRows()
	m = selectKey(t, cfgOnTab(t, m, "Models"), "session.model")
	m2, cmd := m.configKey(ckey("enter"))
	m = run(m2.(chatView), cmd)
	if m.overlay != overlayPicker || m.modelTo == nil {
		t.Fatal("session.model opens the model picker")
	}
	m = sendKey(typeIn(m, "beam"), ckey("enter"))
	if len(sf.set) == 0 || sf.set[len(sf.set)-1] != [2]string{"session.model", "opencode/beam-free"} {
		t.Fatalf("saves the bare model id: %v", sf.set)
	}
}

func cfgTabName(m chatView) string { return m.cfgTabs()[m.cfgTab] }

func cfgOnTab(t *testing.T, m chatView, g string) chatView {
	t.Helper()
	i := slices.Index(m.cfgTabs(), g)
	if i < 0 {
		t.Fatalf("no tab %s in %v", g, m.cfgTabs())
	}
	m.cfgTab, m.pal.sel = i, 0
	return m
}

func TestConfigTabsHaveABlankLineUnder(t *testing.T) {
	t.Parallel()
	m := configChat(knownRows()...)
	for _, g := range m.cfgTabs() {
		if out := screen(cfgOnTab(t, m, g)); !blankUnderTabs(t, out, "You   Appearance   Agent") {
			t.Fatalf("%s: no blank line under the tabs:\n%s", g, out)
		}
	}
}

func TestConfigEveryRowSitsUnderAHeading(t *testing.T) {
	t.Parallel()
	m := configChat(knownRows()...)
	heads := map[string]bool{}
	for _, g := range advGroups {
		heads[g.name] = true
	}
	for _, g := range m.cfgTabs() {
		m := cfgOnTab(t, m, g)
		lines := strings.Split(screen(m), "\n")
		y := rowOf(t, m, "You   Appearance   Agent")
		if s := strings.TrimSpace(lines[y+2]); !heads[s] {
			t.Fatalf("%s: first row %q sits under no heading", g, s)
		}
		for _, l := range lines[y+2:] {
			if strings.TrimSpace(l) == "Other" {
				t.Fatalf("%s: a row falls under Other", g)
			}
		}
	}
}

// blankUnderTabs reports whether the screen row under the line holding tabs is empty where the
// tabs sit.
func blankUnderTabs(t *testing.T, out, tabs string) bool {
	t.Helper()
	lines := strings.Split(out, "\n")
	for y, l := range lines[:len(lines)-1] {
		if i := strings.Index(l, tabs); i >= 0 {
			x := len([]rune(l[:i]))
			below := []rune(lines[y+1])
			return strings.TrimSpace(string(below[x:min(len(below), x+len(tabs))])) == ""
		}
	}
	t.Fatalf("no %q on screen:\n%s", tabs, out)
	return false
}

var _ = config.Groups
var _ api.SettingRow

func TestTheOpenTabAlwaysShows(t *testing.T) {
	t.Parallel()
	m := configChat(knownRows()...)
	for _, w := range []int{40, 60, 90, 140} {
		for _, g := range config.Groups {
			if bar := ansi.Strip(m.tabBar(config.Groups, g, w)); !strings.Contains(bar, g) || ansi.StringWidth(bar) > w {
				t.Errorf("%d wide, %s open: %q", w, g, bar)
			}
		}
	}
}
