//go:build harness

package daemon

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/internal/store"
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
