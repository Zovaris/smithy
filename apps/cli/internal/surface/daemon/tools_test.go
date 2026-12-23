package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

func TestApproveInstallsOnlyKnownTools(t *testing.T) {
	t.Parallel()
	missing := []string{"cargo", "go", "pip", "python3"}
	if in, rest := splitMissing(missing, true); !slices.Equal(in, []string{"go", "python"}) || !slices.Equal(rest, []string{"cargo"}) {
		t.Fatalf("installs %q, missing %q", in, rest)
	}
	if in, rest := splitMissing(missing, false); in != nil || !slices.Equal(rest, missing) {
		t.Fatalf("without mise: installs %q, missing %q", in, rest)
	}
	it := idea{ID: "idea-0", Rev: 1, Text: "x", Tasks: []ideaTask{{PlanTask: PlanTask{Title: "a", PR: 1}}}}
	was := it.planID()
	it.Installs = []string{"go"}
	if it.planID() == was || !strings.Contains(it.planText(), "\nInstalls on this machine: go\n") || !strings.Contains(it.planDoc(), "Installs on this machine: go.") {
		t.Fatalf("not part of the plan shown:\n%s", it.planText())
	}
}

// The tool is there before the first issue exists; a failure asks, and the next try goes on.
func TestToolsComeBeforeTheIssues(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"})
	f.States = append(f.States, "Approved/unstarted")
	r := plans("a")
	r.Tools = []string{"go"}
	sv, _ := ideaServer(t, r)
	sv.toolInstalled = func(string) bool { return false }
	sv.toolsInstallable = func() bool { return true }
	fail, asked := true, []string{}
	sv.installTool = func(_ context.Context, tool string) error {
		if asked = append(asked, tool); fail {
			return errors.New("no network")
		}
		if len(f.Issues()) != 0 {
			t.Error("an issue before its tool")
		}
		return nil
	}
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
	if len(asked) != 0 || !slices.Equal(it.Installs, []string{"go"}) || len(it.Missing) != 0 {
		t.Fatalf("before the yes: ran %q for %+v", asked, it)
	}
	sv.ideaWaits = []time.Duration{}
	if _, err := sv.Answer(it.planID(), planApprove, "me"); err != nil {
		t.Fatal(err)
	}
	stuck := rest(t, sv)
	if stuck.State != ideaStuck || !strings.Contains(stuck.Error, "no network") || len(f.Issues()) != 0 {
		t.Fatalf("%+v", stuck)
	}
	fail = false
	if _, err := sv.Answer(stuck.retryID(), tryAgain, "me"); err != nil {
		t.Fatal(err)
	}
	if got := rest(t, sv); got.State != ideaDone || len(f.Issues()) != 1 {
		t.Fatalf("issues %+v", f.Issues())
	}
}

func TestInstallToolRunsMise(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mise", "shims")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LINEAR_API_KEY", "lin_secret")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := "#!/bin/sh\necho \"$* key=$LINEAR_API_KEY\" > \"$(dirname \"$0\")/ran\"\ncase $4 in zig*) echo first; echo no such version >&2; exit 1;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o755); err != nil { //nolint:gosec // a command must be executable
		t.Fatal(err)
	}
	if !miseWorks() {
		t.Fatal("mise with its shims on the PATH is not seen")
	}
	if err := installTool(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "ran")); string(b) != "use --global --yes go@latest key=\n" {
		t.Fatalf("ran %q", b)
	}
	if err := installTool(context.Background(), "zig"); err == nil || !strings.Contains(err.Error(), "no such version") {
		t.Fatalf("%v", err)
	}
}
