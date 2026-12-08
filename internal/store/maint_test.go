package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fileSize(t *testing.T, p string) int64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func TestDeleteSessionsLeavesOtherEvents(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	for _, sess := range []string{"s-a", "s-a", "s-b", ""} {
		if _, err := s.Append(Event{Kind: "k", Session: sess, Data: json.RawMessage(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.DeleteSessions([]string{"s-a", "s-missing"})
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	if n, err := s.DeleteSessions(nil); err != nil || n != 0 {
		t.Fatalf("no ids: %d, %v", n, err)
	}
	if n, err := s.DeleteSessions([]string{""}); err != nil || n != 0 {
		t.Fatalf("an empty id deleted the events of no session: %d, %v", n, err)
	}
	evs, _ := s.Since(0)
	if len(evs) != 2 || evs[0].Session != "s-b" || evs[1].Session != "" {
		t.Fatalf("left %+v", evs)
	}
}

func TestVacuumShrinksTheFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "smithy.db")
	s := open(t, path)
	if s.Path() != path {
		t.Fatalf("Path = %q", s.Path())
	}
	big := json.RawMessage(`{"t":"` + strings.Repeat("x", 64<<10) + `"}`)
	for range 40 {
		if _, err := s.Append(Event{Kind: "k", Session: "s-big", Data: big}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DeleteSessions([]string{"s-big"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	before := fileSize(t, path)
	if err := s.Vacuum(); err != nil {
		t.Fatal(err)
	}
	after := fileSize(t, path) + fileSize(t, path+"-wal")
	if after >= before/2 {
		t.Fatalf("vacuum left %d of %d bytes", after, before)
	}
}

func TestMemoryBytes(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	if b, n, err := s.MemoryBytes(); err != nil || b != 0 || n != 0 {
		t.Fatalf("empty: %d %d %v", b, n, err)
	}
	if _, err := s.DB().Exec(`INSERT INTO memories (scope, body, tags, created_at, updated_at) VALUES ('user', 'hello world', 'a,b', 'now', 'now')`); err != nil {
		t.Fatal(err)
	}
	if b, n, err := s.MemoryBytes(); err != nil || b != 14 || n != 1 {
		t.Fatalf("one row: %d %d %v", b, n, err)
	}
}
