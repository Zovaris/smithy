package tasks

import (
	"path/filepath"
	"testing"
)

func TestAPlanRemembersTheSessionItWasMadeIn(t *testing.T) {
	dir := t.TempDir()
	if s := SessionOf(dir); s != "" {
		t.Errorf("nobody noted one: %q", s)
	}
	for _, id := range []string{"", "s-1", "s-2"} { // no session, the one that made it, one that came back to it
		if err := NoteSession(dir, id); err != nil {
			t.Fatal(err)
		}
	}
	if s := SessionOf(dir); s != "s-1" {
		t.Errorf("the first one stays: %q", s)
	}
	if err := NoteSession(filepath.Join(dir, "gone"), "s-1"); err == nil {
		t.Error("a folder that is not there cannot remember")
	}
}
