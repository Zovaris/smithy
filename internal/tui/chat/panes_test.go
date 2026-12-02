//go:build harness

package chat

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPaneKeysWorkWithoutOptionAsMeta(t *testing.T) {
	t.Parallel()
	left, right := tea.KeyPressMsg{Code: ']', Mod: tea.ModCtrl}, tea.KeyPressMsg{Code: '\\', Mod: tea.ModCtrl}
	m := splitChat(t, 180)
	m = cpress(m, right)
	if m.current != "s-b" {
		t.Fatalf("%s does not focus the right pane: %q", right.String(), m.current)
	}
	m = cpress(m, left)
	if m.current != "s-a" {
		t.Fatalf("%s does not focus the left pane: %q", left.String(), m.current)
	}
	if paneN("alt+1") != 1 || paneN("alt+2") != 2 {
		t.Fatal("alt+1 and alt+2 stop working")
	}
}

func TestPaneKeyHintsFollowTheOS(t *testing.T) {
	t.Parallel()
	if got := paneKeyOn("darwin", 1) + " " + paneKeyOn("darwin", 2); got != "ctrl+] ctrl+\\" {
		t.Fatalf("macOS hints %q", got)
	}
	if got := paneKeyOn("linux", 1) + " " + paneKeyOn("linux", 2); got != "alt+1 alt+2" {
		t.Fatalf("linux hints %q", got)
	}
}
