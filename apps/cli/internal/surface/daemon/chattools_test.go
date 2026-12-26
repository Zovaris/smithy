package daemon

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
)

// A bot files an issue without the tracker's key. It never lands in a status that would build it.
func TestABotFilesAnIssueThatWaits(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.statuses": "Approved", "auto.spec_statuses": "Triage"})
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	answering(sv, "ok")
	id, err := sv.ChatStart(connect.Request{Text: "hi", Project: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	key := sv.BusKey(id)
	said, err := sv.MakeIssue(t.Context(), key, api.IssueReq{Title: "Dark mode", Body: "Why and how"})
	if err != nil || !strings.Contains(said, "Created TK-1: https://") || !strings.Contains(said, "a person moves it to Approved") {
		t.Fatalf("%q %v", said, err)
	}
	if got := f.Issues()[0]; got.Title != "Dark mode" || got.Body != "Why and how" || got.State != "Backlog" || !slices.Equal(got.Labels, []string{"intake"}) {
		t.Fatalf("%+v", got)
	}
	if _, err := sv.MakeIssue(t.Context(), key, api.IssueReq{Title: "x", Body: "use 123456789:" + strings.Repeat("A", 35)}); err == nil || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("a secret: %v", err)
	}
	other, err := sv.StartSession("claude", t.TempDir(), "", "me")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.MakeIssue(t.Context(), sv.BusKey(other.ID), api.IssueReq{Title: "x", Body: "y"}); err == nil {
		t.Fatal("a session outside a chat filed one")
	}
	if n := len(f.Issues()); n != 1 {
		t.Fatalf("%d issues", n)
	}

	t.Setenv("LINEAR_API_KEY", "")
	if said, err = sv.MakeIssue(t.Context(), key, api.IssueReq{Title: "Light mode", Body: "b"}); err != nil || !strings.Contains(said, "Created B-1") {
		t.Fatalf("%q %v", said, err)
	}
	if ts, _ := board.New(sv.st).List(""); len(ts) != 1 || ts[0].Title != "Light mode" || !slices.Equal(ts[0].Labels, []string{board.IntakeLabel}) {
		t.Fatalf("%+v", ts)
	}
}
