//go:build harness

package memory

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// at sets the memory clock to days ago for the writes in f.
func at(t *testing.T, days int, f func()) {
	t.Helper()
	old := clock
	clock = func() time.Time { return time.Now().Add(-time.Duration(days) * 24 * time.Hour) }
	defer func() { clock = old }()
	f()
}

func used(t *testing.T, s *Store, id int64, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := s.db.Exec(`UPDATE memories SET use_count = use_count + 1, last_used_at = ? WHERE id = ?`, now(), id); err != nil {
			t.Fatal(err)
		}
	}
}

func filler(t *testing.T, s *Store, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		m, _, err := s.Add(Memory{Scope: Project, Project: "p", Body: fmt.Sprintf("popular fact %d %s", i, strings.Repeat("padding ", 30))}, me)
		if err != nil {
			t.Fatal(err)
		}
		used(t, s, m.ID, 20)
	}
}

func TestBlockKeepsAnOldPinnedMemory(t *testing.T) {
	s, _ := open(t)
	var old Memory
	at(t, 400, func() { old, _, _ = s.Add(Memory{Scope: User, Body: "Reply in Spanish, always."}, me) })
	filler(t, s, 40)
	if b, _ := s.Block("p", "", Budget); strings.Contains(b, "Reply in Spanish") {
		t.Fatal("an old unused memory should fall out before it is pinned")
	}
	if _, err := s.Pin(old.ID, true); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Block("p", "", Budget)
	if !strings.Contains(b, "Reply in Spanish") || strings.Index(b, "Reply in Spanish") > strings.Index(b, "popular fact") {
		t.Fatalf("pinned memory missing or not first:\n%s", b)
	}
}

func TestBlockCapsPinnedAtHalfTheBudget(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	for i := 0; i < 40; i++ {
		m, _, _ := s.Add(Memory{Scope: Project, Project: "p", Body: fmt.Sprintf("pinned %d %s", i, strings.Repeat("x ", 60))}, me)
		s.Pin(m.ID, true)
	}
	if !s.PinnedOver("p", Budget) {
		t.Fatal("40 long pinned memories should be over half the budget")
	}
	b, _ := s.Block("p", "", Budget)
	if len(b) > Budget+IndexBudget {
		t.Fatalf("block is %d bytes", len(b))
	}
}

func TestBlockRanksARelevantOldMemoryOverAPopularOne(t *testing.T) {
	s, _ := open(t)
	at(t, 200, func() {
		s.Add(Memory{Scope: Project, Project: "p", Body: "The billing webhook retries 5 times with backoff.", Tags: "billing stripe webhook"}, me)
	})
	filler(t, s, 40)
	if b, _ := s.Block("p", "", Budget); strings.Contains(b, "billing webhook") {
		t.Fatal("without a hint the old memory should not fit")
	}
	b, _ := s.Block("p", "fix the stripe billing webhook retries", Budget)
	if !strings.Contains(b, "billing webhook") {
		t.Fatalf("the relevant memory is not in the block:\n%s", b)
	}
}

func TestBlockIndexListsTopicsAndTruncates(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	s.Add(Memory{Scope: User, Topic: "style/tone", Body: "short replies"}, me)
	for i := 0; i < 300; i++ {
		s.Add(Memory{Scope: Project, Project: "p", Topic: fmt.Sprintf("area-%03d/some-long-topic-name", i), Body: fmt.Sprintf("fact %d", i)}, me)
	}
	b, _ := s.Block("p", "", Budget)
	i := strings.Index(b, "Topics saved")
	if i < 0 || !strings.Contains(b[i:], "user: style/tone") || !strings.Contains(b[i:], "project: ") {
		t.Fatalf("no topic index:\n%s", b)
	}
	if !strings.Contains(b[i:], "more, use memory_search") {
		t.Fatalf("index not truncated:\n%s", b[i:])
	}
	if idx := b[i:]; len(idx) > IndexBudget+len(Close) {
		t.Fatalf("index is %d bytes", len(idx))
	}
}

func TestSessionHint(t *testing.T) {
	t.Parallel()
	h := SessionHint(t.TempDir(), "fix the login bug")
	if !strings.Contains(h, "fix the login bug") {
		t.Fatalf("hint %q", h)
	}
}

func TestCLIPinAndUnpin(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	m, _, _ := s.Add(Memory{Scope: User, Body: "Reply in Spanish."}, me)
	var out strings.Builder
	if err := run(s, "pin", []string{fmt.Sprint(m.ID)}, nil, "p", "", &out); err != nil || !strings.Contains(out.String(), "pinned #") {
		t.Fatalf("pin: %v %q", err, out.String())
	}
	if g, _ := s.Get(m.ID); !g.Pinned {
		t.Fatal("not pinned")
	}
	if err := run(s, "unpin", []string{fmt.Sprint(m.ID)}, nil, "p", "", &out); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Get(m.ID); g.Pinned {
		t.Fatal("still pinned")
	}
}
