//go:build harness

package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func typeText(m chatView, s string) chatView {
	for _, r := range s {
		m = cpress(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestRoleChainEditorAddsMovesAndRemoves(t *testing.T) {
	t.Parallel()
	rows := knownRows()
	for i := range rows {
		if rows[i].Key == "roles.main" {
			rows[i].Value = "claude:opus,codex:gpt-5"
		}
	}
	m := configChat(rows...)
	f := m.cfg.(*fakeSettings)
	m = cpress(selectKey(t, m, "roles.main"), ckey("enter"))
	if m.cfgEd == nil || m.cfgEd.kind != "chain" || strings.Join(m.cfgEd.opts, ",") != "claude:opus,codex:gpt-5" {
		t.Fatalf("a role opens its chain: %+v", m.cfgEd)
	}
	m = typeText(m, "mygw:sonnet")
	m = cpress(m, ckey("enter"))
	if m.cfgEd == nil || strings.Join(m.cfgEd.opts, ",") != "claude:opus,codex:gpt-5,mygw:sonnet" {
		t.Fatalf("enter with a typed entry adds a fallback: %+v", m.cfgEd)
	}
	if !strings.Contains(ansi.Strip(screen(m)), "primary") {
		t.Errorf("the first entry reads as the primary:\n%s", ansi.Strip(screen(m)))
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift})
	if strings.Join(m.cfgEd.opts, ",") != "claude:opus,mygw:sonnet,codex:gpt-5" {
		t.Fatalf("shift+up moves the entry up: %v", m.cfgEd.opts)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyDelete})
	if strings.Join(m.cfgEd.opts, ",") != "claude:opus,mygw:sonnet" {
		t.Fatalf("delete removes the entry: %v", m.cfgEd.opts)
	}
	m = cpress(m, tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if strings.Join(m.cfgEd.opts, ",") != "mygw:sonnet,claude:opus" {
		t.Fatalf("ctrl+t makes the entry the primary: %v", m.cfgEd.opts)
	}
	m = cpress(m, ckey("enter"))
	if len(f.set) == 0 || f.set[len(f.set)-1] != [2]string{"roles.main", "mygw:sonnet,claude:opus"} {
		t.Fatalf("enter on an empty field saves the chain: %v", f.set)
	}
}

func TestRoleChainEditorRefusesABadEntry(t *testing.T) {
	t.Parallel()
	m := configChat(knownRows()...)
	m = cpress(selectKey(t, m, "roles.decisions"), ckey("enter"))
	m = typeText(m, "BadEntry")
	m = cpress(m, ckey("enter"))
	if m.cfgEd == nil || len(m.cfgEd.opts) != 0 || m.cfgEd.text != "BadEntry" {
		t.Fatalf("a bad entry stays in the field: %+v", m.cfgEd)
	}
}
