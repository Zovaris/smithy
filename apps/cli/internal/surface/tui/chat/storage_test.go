package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type storageSessions struct {
	shellSessions
	rep     api.StorageReport
	wts     api.StorageWorktrees
	cleaned []string
	removed []api.StorageRemove
}

func (f *storageSessions) Storage(_ context.Context, days int) (api.StorageReport, error) {
	r := f.rep
	r.Days = days
	return r, nil
}

func (f *storageSessions) StorageClean(_ context.Context, action string, days int) (api.StorageFreed, error) {
	f.cleaned = append(f.cleaned, action)
	return api.StorageFreed{Action: action, Freed: 3 << 20, Removed: 2}, nil
}

func (f *storageSessions) StorageWorktrees(context.Context) (api.StorageWorktrees, error) {
	return f.wts, nil
}

func (f *storageSessions) RemoveWorktree(_ context.Context, r api.StorageRemove) (api.StorageFreed, error) {
	f.removed = append(f.removed, r)
	if r.Path == "/w/wt-dirty" && !r.Force {
		return api.StorageFreed{}, errors.New("daemon /v1/storage/worktrees/remove: the worktree has uncommitted changes")
	}
	return api.StorageFreed{Action: "worktree", Freed: 1 << 20, Removed: 1}, nil
}

func TestStorageCleansAndDeletesWorktreesAfterAYes(t *testing.T) {
	t.Parallel()
	f := &storageSessions{
		rep: api.StorageReport{Home: "/h/.smithy", Total: 50 << 20, Prunable: 2, Parts: []api.StoragePart{
			{Key: "sessions", Label: "Sessions", Bytes: 1 << 20, Count: 3},
			{Key: "sessions_archived", Label: "Archived sessions", Bytes: 9 << 20, Count: 5, Clean: "sessions"},
			{Key: "logs", Label: "Logs", Bytes: 4 << 20, Count: 2, Clean: "logs"},
		}},
		wts: api.StorageWorktrees{Repos: []api.StorageRepo{{Repo: "/w/repo", Name: "repo", Worktrees: []api.StorageWorktree{
			{Path: "/w/wt-done", Branch: "feat/done", Kind: "smithy", Bytes: 2 << 20, Merged: true, PR: &api.StoragePR{Number: 12, State: "MERGED"}},
			{Path: "/w/wt-dirty", Branch: "feat/dirty", Kind: "agent", Bytes: 1 << 20, Dirty: true},
		}}}},
	}
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.sess = f
	m = typeIn(m, "/storage")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayStorage {
		t.Fatalf("overlay %v", m.overlay)
	}
	for _, s := range []string{"Storage", "50.0MB", "Archived sessions", "2 older than 30 days", "feat/done", "#12 merged", "uncommitted", "enter deletes 1 merged"} {
		if !strings.Contains(out, s) {
			t.Fatalf("no %q:\n%s", s, out)
		}
	}
	m = cpress(m, ckey("enter"))
	if !strings.Contains(screen(m), "Delete 2 archived sessions older than 30 days?") {
		t.Fatalf("no question:\n%s", screen(m))
	}
	m = cpress(m, ckey("n"))
	if len(f.cleaned) != 0 || m.storage.ask != "" {
		t.Fatal("n still cleaned")
	}
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("y"))
	if len(f.cleaned) != 1 || f.cleaned[0] != "sessions" {
		t.Fatalf("cleaned %v", f.cleaned)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("y"))
	if len(f.removed) != 1 || !f.removed[0].Merged || f.removed[0].Repo != "/w/repo" {
		t.Fatalf("delete merged: %+v", f.removed)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if !strings.Contains(screen(m), "It has uncommitted changes") {
		t.Fatalf("dirty question:\n%s", screen(m))
	}
	m = cpress(m, ckey("y"))
	if len(f.removed) != 1 || !strings.Contains(screen(m), "Delete anyway?") {
		t.Fatalf("one yes removed a dirty worktree: %+v\n%s", f.removed, screen(m))
	}
	m = cpress(m, ckey("y"))
	if len(f.removed) != 2 || !f.removed[1].Force || f.removed[1].Path != "/w/wt-dirty" {
		t.Fatalf("second yes: %+v", f.removed)
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayNone {
		t.Fatal("esc kept the box")
	}
}
