//go:build harness

package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/memory"
)

type fakeMemory struct {
	fakeSettings
	dir, q   string
	edited   string
	forgot   int64
	reviewed map[int64]bool
	fail     error
	empty    bool
	pinned   map[int64]bool
}

func (f *fakeMemory) Memories(_ context.Context, dir, q string) (memoryView, error) {
	f.dir, f.q = dir, q
	if f.fail != nil {
		return memoryView{}, f.fail
	}
	if f.empty {
		return memoryView{}, nil
	}
	v := memoryView{
		Memories: []memory.Memory{
			{ID: 1, Scope: "project", Topic: "build", Body: "Run tests with -tags harness", Tags: "go", Status: "active", Agent: "claude", Uses: 3},
			{ID: 2, Scope: "user", Body: "Prefers short replies", Status: "active", Uses: 1},
		},
	}
	if f.reviewed[3] == false && len(f.reviewed) == 0 {
		v.Proposals = []memory.Memory{{ID: 3, Scope: "user", Body: "Likes tables", Status: "proposed", Agent: "codex"}}
	}
	if q != "" {
		v.Memories = v.Memories[:1]
	}
	for i := range v.Memories {
		v.Memories[i].Pinned = f.pinned[v.Memories[i].ID]
	}
	v.PinnedOver = f.pinned[2]
	if f.pinned[2] && !f.pinned[1] {
		v.Memories[0], v.Memories[1] = v.Memories[1], v.Memories[0] // pinned first, like the daemon
	}
	return v, nil
}

func (f *fakeMemory) EditMemory(_ context.Context, id int64, body, _ string) error {
	f.edited = body
	return nil
}

func (f *fakeMemory) ForgetMemory(_ context.Context, id int64) error {
	f.forgot = id
	return nil
}

func (f *fakeMemory) ReviewMemory(_ context.Context, id int64, approve bool) error {
	if f.reviewed == nil {
		f.reviewed = map[int64]bool{}
	}
	f.reviewed[id] = approve
	return nil
}

func (f *fakeMemory) PinMemory(_ context.Context, id int64, pin bool) error {
	if f.pinned == nil {
		f.pinned = map[int64]bool{}
	}
	f.pinned[id] = pin
	return nil
}

func TestMemoryPinsAndWarnsOverHalf(t *testing.T) {
	t.Parallel()
	f := &fakeMemory{reviewed: map[int64]bool{3: true}}
	m := openMemoryTest(f)
	m = cpress(m, ckey("p"))
	if !f.pinned[1] {
		t.Fatalf("pinned %v", f.pinned)
	}
	out := screen(m)
	for _, s := range []string{"#1 pinned", "pinned · project", "unpin"} {
		if !strings.Contains(out, s) {
			t.Fatalf("%q missing:\n%s", s, out)
		}
	}
	m = cpress(cpress(m, ckey("down")), ckey("p"))
	if out := screen(m); !strings.Contains(out, "over half the block") {
		t.Fatalf("no warning:\n%s", out)
	}
	if sel, _ := m.memSelected(); sel.ID != 2 {
		t.Fatalf("selection moved to #%d after the pin, want #2", sel.ID)
	}
	cpress(cpress(m, ckey("up")), ckey("p"))
	if f.pinned[1] {
		t.Fatal("p did not unpin")
	}
}

func openMemoryTest(f *fakeMemory) chatView {
	m := newChatTest(0)
	m.height = 40
	m.cfg = f
	m.dir = "/work/app"
	return cpress(typeIn(m, "/memory"), ckey("enter"))
}

func TestMemoryListsProposalsAndMemories(t *testing.T) {
	t.Parallel()
	f := &fakeMemory{}
	m := openMemoryTest(f)
	if f.dir != "/work/app" || m.overlay != overlayMemory {
		t.Fatalf("dir %q overlay %v", f.dir, m.overlay)
	}
	out := screen(m)
	for _, s := range []string{"Memory", "Proposals", "#3", "Likes tables", "by codex", "#1", "Run tests with -tags harness", "project · by claude · 3 uses", "1 use", "user", "approve", "reject", "smithy memory export"} {
		if !strings.Contains(out, s) {
			t.Fatalf("%q missing:\n%s", s, out)
		}
	}
}

func TestMemoryApprovesAProposal(t *testing.T) {
	t.Parallel()
	f := &fakeMemory{}
	m := openMemoryTest(f)
	m = cpress(m, ckey("a"))
	if !f.reviewed[3] {
		t.Fatalf("reviewed %v", f.reviewed)
	}
	if out := screen(m); !strings.Contains(out, "#3 approved") || strings.Contains(out, "Likes tables") {
		t.Fatalf("after approve:\n%s", out)
	}
}

func TestMemoryRejectsAProposal(t *testing.T) {
	t.Parallel()
	f := &fakeMemory{}
	cpress(openMemoryTest(f), ckey("r"))
	if v, ok := f.reviewed[3]; !ok || v {
		t.Fatalf("reviewed %v", f.reviewed)
	}
}

func TestMemorySearchEditAndForget(t *testing.T) {
	t.Parallel()
	f := &fakeMemory{}
	m := openMemoryTest(f)
	m = cpress(m, ckey("/"))
	m = typeIn(m, "tests")
	if out := screen(m); !strings.Contains(out, "/tests") {
		t.Fatalf("query not shown:\n%s", out)
	}
	m = cpress(m, ckey("enter"))
	if f.q != "tests" {
		t.Fatalf("searched %q", f.q)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("e"))
	if m.mem.edit == nil || !strings.Contains(screen(m), "Edit memory #1") {
		t.Fatalf("no editor:\n%s", screen(m))
	}
	m = typeIn(m, " now")
	m = cpress(m, ckey("enter"))
	if f.edited != "Run tests with -tags harness now" {
		t.Fatalf("edited %q", f.edited)
	}
	m = cpress(m, ckey("x"))
	if !strings.Contains(screen(m), "Forget memory #1?") {
		t.Fatalf("no confirm:\n%s", screen(m))
	}
	m = cpress(m, ckey("n"))
	if f.forgot != 0 {
		t.Fatal("forgot without y")
	}
	m = cpress(cpress(m, ckey("x")), ckey("y"))
	if f.forgot != 1 {
		t.Fatalf("forgot %d", f.forgot)
	}
}

func TestMemoryEmptyAndError(t *testing.T) {
	t.Parallel()
	if out := screen(openMemoryTest(&fakeMemory{empty: true})); !strings.Contains(out, "No memories yet") {
		t.Fatalf("empty:\n%s", out)
	}
	if out := screen(openMemoryTest(&fakeMemory{fail: errors.New("store closed")})); !strings.Contains(out, "store closed") {
		t.Fatalf("error:\n%s", out)
	}
}
