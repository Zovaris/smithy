package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestCommitDurabilitySettings pins the settings that make an acknowledged write survive a crash:
// WAL journaling and synchronous=FULL (2), which fsyncs the log on every commit.
func TestCommitDurabilitySettings(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	var mode string
	if err := s.DB().QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode %q, want wal", mode)
	}
	var sync int
	if err := s.DB().QueryRow(`PRAGMA synchronous`).Scan(&sync); err != nil {
		t.Fatal(err)
	}
	if sync != 2 {
		t.Fatalf("synchronous %d, want 2 (FULL)", sync)
	}
}

// TestAppendCursorSurvivesReopen checks the prepared insert inside AppendCursor's transaction: the
// event and the cursor committed together are both there after a close and reopen.
func TestAppendCursorSurvivesReopen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "smithy.db")
	s := open(t, path)
	seq, err := s.AppendCursor(&Event{Kind: "event", Session: "s1", Data: json.RawMessage(`{"n":2}`)}, "src", "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendCursor(nil, "src", "43"); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s = open(t, path)
	got, err := s.Since(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Seq != seq || got[0].Kind != "event" || string(got[0].Data) != `{"n":2}` {
		t.Fatalf("events after reopen %+v, want the one appended event", got)
	}
	cur, err := s.Cursor("src")
	if err != nil {
		t.Fatal(err)
	}
	if cur != "43" {
		t.Fatalf("cursor %q, want 43", cur)
	}
}
