package tasktree

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func TestAnnounceWritesSessionStarted(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	end := Announce(st, Start{ID: "t-1", Agent: "claude", Model: "haiku", Role: "build", Parent: "t-0", Dir: "/w", Title: "x"})
	end("done")
	evs, _ := st.Since(0)
	if len(evs) != 2 || evs[0].Kind != "session_started" || evs[1].Kind != "session_status" || evs[0].Session != "t-1" {
		t.Fatalf("%+v", evs)
	}
	var s map[string]string
	json.Unmarshal(evs[0].Data, &s)
	if s["parent"] != "t-0" || s["role"] != "build" || s["model"] != "haiku" || s["status"] != "working" {
		t.Fatalf("%v", s)
	}
}
