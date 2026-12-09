package daemon

import (
	"encoding/json"
	"time"

	"context"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func TestArchiveSessionPersistsAndReplays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	reopen := func() (*Server, *store.Store) {
		st, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		sv, err := New(st, "token", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return sv, st
	}
	sv, st := reopen()
	if _, err := sv.Append(KindSessionStarted, "s-old", Session{ID: "s-old", Status: StatusDone}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	sv, st = reopen()
	s, err := sv.SetSessionArchived("s-old", true)
	if err != nil || !s.Archived {
		t.Fatalf("archive: %+v %v", s, err)
	}
	if _, err := sv.SetSessionArchived("s-none", true); err == nil {
		t.Fatal("archived a missing session")
	}
	st.Close()
	sv, st = reopen()
	t.Cleanup(func() { _ = st.Close() })
	if got, _ := sv.session("s-old"); !got.Archived {
		t.Fatalf("archive lost on replay: %+v", got)
	}
	if s, _ := sv.SetSessionArchived("s-old", false); s.Archived {
		t.Fatalf("unarchive: %+v", s)
	}
}

func TestArchiveSessionOverHTTP(t *testing.T) {
	sv, url, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	res := do(t, "PUT", url+"/v1/sessions/"+id+"/archive", `{"archived":true}`, auth)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("archive: %d", res.StatusCode)
	}
	if s, _ := sv.session(id); !s.Archived {
		t.Fatalf("not archived: %+v", s)
	}
	res = do(t, "PUT", url+"/v1/sessions/"+id+"/archive", `nope`, auth)
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatalf("bad body: %d", res.StatusCode)
	}
}

func TestSweepArchiveIdleSkipsLiveAndWaiting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("SMITHY_CONFIG", filepath.Join(home, "config.json"))
	st, err := store.Open(filepath.Join(home, "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	sv, err := New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-20 * 24 * time.Hour)
	fresh := time.Now().Add(-2 * 24 * time.Hour)
	for id, s := range map[string]Session{
		"s-idle":    {ID: "s-idle", Status: StatusDone, Updated: old},
		"s-failed":  {ID: "s-failed", Status: StatusFailed, Updated: old},
		"s-fresh":   {ID: "s-fresh", Status: StatusDone, Updated: fresh},
		"s-working": {ID: "s-working", Status: StatusWorking, Updated: old},
		"s-waiting": {ID: "s-waiting", Status: StatusNeedsYou, Updated: old},
	} {
		if _, err := sv.Append(KindSessionStarted, id, s); err != nil {
			t.Fatal(err)
		}
	}
	sv, err = New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	for id, at := range map[string]time.Time{"s-idle": old, "s-failed": old, "s-fresh": fresh, "s-working": old, "s-waiting": old} {
		sv.sessions[id].s.Updated, sv.sessions[id].s.Active = at, at
	}
	sv.sessions["s-working"].s.Status, sv.sessions["s-waiting"].s.Status = StatusWorking, StatusNeedsYou
	sv.mu.Unlock()
	if n := sv.SweepArchive(); n != 0 {
		t.Fatalf("archived %d with the setting off", n)
	}
	if err := config.Set(config.UserFile(), "sessions.auto_archive", "10d"); err != nil {
		t.Fatal(err)
	}
	if n := sv.SweepArchive(); n != 2 {
		t.Fatalf("archived %d, want 2", n)
	}
	for id, want := range map[string]bool{"s-idle": true, "s-failed": true, "s-fresh": false, "s-working": false, "s-waiting": false} {
		if got, _ := sv.session(id); got.Archived != want {
			t.Errorf("%s archived = %v, want %v", id, got.Archived, want)
		}
	}
	if s, _ := sv.SetSessionArchived("s-idle", false); s.Archived {
		t.Fatal("restore failed")
	}
	if n := sv.SweepArchive(); n != 0 {
		t.Fatalf("second sweep archived %d, want 0 (a restore counts as activity)", n)
	}
}

func TestArchiveTurnSessionsHidesFakeChatTurns(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, s := range []Session{
		{ID: "chat", Title: "fix the build", Status: StatusDone},
		{ID: "h-1", Title: "turn-1.prompt.md", Parent: "chat", Status: StatusDone},
		{ID: "h-2", Title: "turn-12.prompt.md", Parent: "chat", Status: StatusDone},
		{ID: "h-3", Title: "turn-1.prompt.md", Status: StatusDone},
		{ID: "h-4", Title: "turn-1.prompt.md", Parent: "warden:w", Status: StatusDone},
		{ID: "t-1", Title: "review the diff", Parent: "chat", Status: StatusDone},
		{ID: "h-5", Title: "turn-x.prompt.md", Parent: "chat", Status: StatusDone},
	} {
		b, _ := json.Marshal(s)
		if _, err := st.Append(store.Event{Kind: KindSessionStarted, Session: s.ID, Data: b}); err != nil {
			t.Fatal(err)
		}
	}
	sv, err := New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := sv.ArchiveTurnSessions(); n != 2 {
		t.Fatalf("archived %d, want 2", n)
	}
	for id, want := range map[string]bool{"chat": false, "h-1": true, "h-2": true, "h-3": false, "h-4": false, "t-1": false, "h-5": false} {
		if got, _ := sv.session(id); got.Archived != want {
			t.Errorf("%s archived=%v, want %v", id, got.Archived, want)
		}
	}
	if n := sv.ArchiveTurnSessions(); n != 0 {
		t.Fatalf("second run archived %d, want 0", n)
	}
}
