package store

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestNoticesNewestFirstReadPerReader(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	a, err := s.AddNotice(Notice{Key: "k1", Kind: "decision", Title: "Decision needed", Decision: "ask:1"})
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.AddNotice(Notice{Key: "k1", Kind: "decision", Title: "dup"}); again.ID != a.ID {
		t.Fatalf("same key made a second notice: %d vs %d", again.ID, a.ID)
	}
	b, _ := s.AddNotice(Notice{Key: "k2", Kind: "ci_red", Server: "box", Title: "CI red"})
	ns, unread, err := s.Notices("local", 50)
	if err != nil || len(ns) != 2 || ns[0].ID != b.ID || unread != 2 || ns[0].Server != "box" {
		t.Fatalf("got %+v unread %d err %v", ns, unread, err)
	}
	if err := s.MarkNoticesRead("local", []int64{a.ID}); err != nil {
		t.Fatal(err)
	}
	ns, unread, _ = s.Notices("local", 50)
	if unread != 1 || !ns[1].Read || ns[0].Read {
		t.Fatalf("after one read: %+v unread %d", ns, unread)
	}
	if _, u, _ := s.Notices("phone", 50); u != 2 {
		t.Fatalf("another reader shares the read marks: unread %d", u)
	}
	if err := s.MarkNoticesRead("phone", nil); err != nil {
		t.Fatal(err)
	}
	if _, u, _ := s.Notices("phone", 50); u != 0 {
		t.Fatalf("mark all read left %d unread", u)
	}
	if err := s.AnswerNotice(a.ID, "yes (by ana)"); err != nil {
		t.Fatal(err)
	}
	ns, _, _ = s.Notices("local", 50)
	if ns[1].Answered != "yes (by ana)" {
		t.Fatalf("answer not kept: %+v", ns[1])
	}
}

func TestNoticesAreCapped(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	for i := range MaxNotices + 5 {
		if _, err := s.AddNotice(Notice{Key: strconv.Itoa(i), Kind: "stuck", Title: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	ns, unread, _ := s.Notices("local", 1000)
	if len(ns) != MaxNotices || unread != MaxNotices {
		t.Fatalf("kept %d (unread %d), want %d", len(ns), unread, MaxNotices)
	}
	if _, err := s.AddNotice(Notice{Key: "old", Kind: "stuck", Title: "old", Time: time.Now().Add(-NoticeAge - time.Hour)}); err != nil {
		t.Fatal(err)
	}
	ns, _, _ = s.Notices("local", 1000)
	for _, n := range ns {
		if n.Key == "old" {
			t.Fatal("a notice older than NoticeAge was kept")
		}
	}
}
