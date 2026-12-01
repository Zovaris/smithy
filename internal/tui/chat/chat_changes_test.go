//go:build harness

package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/daemon"
	"github.com/charmbracelet/x/ansi"
)

func changesView(t *testing.T) chatView {
	m := layoutView(140)
	m.branch = "feat/side"
	busEv(t, &m, daemon.KindSessionChanges, "s1", api.SessionChanges{Session: "s1", Branch: "feat/side", Added: 120, Removed: 8, Files: 3, GH: true,
		PR:   &api.ChangePR{Number: 42, Title: "Sidebar shows the branch and its PR with a long title", URL: "https://github.com/a/b/pull/42", Checks: "failing", Draft: true},
		Mine: []api.ChangePR{{Number: 7, Title: "one", URL: "u7", Checks: "ok"}, {Number: 8, Title: "two", URL: "u8"}, {Number: 9, Title: "three", URL: "u9"}, {Number: 10, Title: "four", URL: "u10"}}})
	return m
}

func TestSidebarChangesSection(t *testing.T) {
	m := changesView(t)
	if !m.sideOn() {
		t.Fatal("changes alone do not open the sidebar")
	}
	rows, urls := m.sideRows()
	out := ansi.Strip(strings.Join(rows, "\n"))
	for _, want := range []string{"changes", "feat/side", "+120", "−8", "3 files", "#42", "draft", "failing", "#7", "#9", "+1 more"} {
		if !strings.Contains(out, want) {
			t.Fatalf("sidebar lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "on feat") {
		t.Fatalf("pulse repeats the branch the changes block shows:\n%s", out)
	}
	if strings.Contains(out, "#10") {
		t.Fatalf("the PR list is not capped:\n%s", out)
	}
	if strings.Index(out, "context") > strings.Index(out, "changes") || strings.Index(out, "pulse") > strings.Index(out, "context") {
		t.Fatalf("sections out of order:\n%s", out)
	}
	found := false
	for i, r := range rows {
		if strings.Contains(ansi.Strip(r), "#42") {
			found = urls[i] == "open:https://github.com/a/b/pull/42"
		}
	}
	if !found {
		t.Fatalf("the branch PR row does not open its URL: %q", urls)
	}
}

func TestSidebarChangesWithoutGH(t *testing.T) {
	m := layoutView(140)
	busEv(t, &m, daemon.KindSessionChanges, "s1", api.SessionChanges{Session: "s1", Branch: "main"})
	out := ansi.Strip(strings.Join(m.sidebar(40), "\n"))
	if !strings.Contains(out, "main") || strings.Contains(out, "#") || strings.Contains(out, "no PR") {
		t.Fatalf("without gh the PR rows should hide:\n%s", out)
	}
}

func TestSidebarChangesClickOpensWithoutRemoving(t *testing.T) {
	m := changesView(t)
	rows, _ := m.sideRows()
	y := -1
	for i, r := range rows {
		if strings.Contains(ansi.Strip(r), "#7") {
			y = i
		}
	}
	got := ""
	m.opener = func(u string) error { got = u; return nil }
	_, cmd := m.click(tea.MouseClickMsg{X: m.sideX() + m.sideW() - 2, Y: headRows + 1 + y, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("click on a PR row did nothing")
	}
	cmd()
	if got != "u7" {
		t.Fatalf("opened %q, want u7", got)
	}
}
