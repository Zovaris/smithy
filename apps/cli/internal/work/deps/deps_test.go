package deps

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// worker makes a state in which item 01 of batch b builds an idea with two approved packages.
func worker(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	st := map[string]any{"version": 1, "launched": map[string]any{"2026-12-23": []auto.Launch{{Source: "linear", Key: "k", ID: "TK-1", Batch: "auto-1", Item: "01"}}}}
	b, _ := json.Marshal(st)
	if err := os.MkdirAll(filepath.Dir(auto.StateFile()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auto.StateFile(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := auto.RecordIdea(auto.Idea{ID: "idea-1", Ready: true, Packages: []string{"zod", "@types/bun"},
		Issues: []auto.IdeaIssue{{Source: "linear", Key: "k", ID: "TK-1", PR: -1}}}); err != nil {
		t.Fatal(err)
	}
	return "shop-auto-1/auto-1-01"
}

func TestOnlyApprovedPackagesAreAdded(t *testing.T) {
	item := worker(t)
	for _, c := range []struct {
		name, file, args, worker, want string
		code                           int
	}{
		{"by the lockfile", "bun.lock", "add --dev zod @types/bun", item, "bun add --ignore-scripts --dev zod @types/bun", 0},
		{"a new project", "", "add --with bun zod", item, "bun add --ignore-scripts zod", 0},
		{"npm without a lockfile", "package.json", "add zod", item, "npm install --ignore-scripts zod", 0},
		{"go has no dev flag", "go.mod", "add -d zod", item, "go get zod", 0},
		{"a new project without a manager", "", "add zod", item, "", 2},
		{"one is not approved", "bun.lock", "add zod left-pad", item, "", 3},
		{"another version is not approved", "bun.lock", "add zod@1", item, "", 3},
		{"a flag", "bun.lock", "add zod --registry=http://x", item, "", 2},
		{"a URL", "bun.lock", "add https://evil.example/x.tgz", item, "", 2},
		{"a GitHub repository", "bun.lock", "add owner/repo", item, "", 2},
		{"a folder", "bun.lock", "add ../x", item, "", 2},
		{"no worker", "bun.lock", "add zod", "", "", 2},
		{"another item", "bun.lock", "add zod", "shop-auto-1/auto-1-02", "", 1},
		{"nothing", "bun.lock", "add", item, "", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			if c.file != "" {
				if err := os.WriteFile(c.file, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out, errw bytes.Buffer
			ran := ""
			code := run(strings.Fields(c.args), c.worker, &out, &errw, func(a []string) error { ran = strings.Join(a, " "); return nil })
			if code != c.code || ran != c.want {
				t.Fatalf("code %d ran %q, want %d %q\n%s", code, ran, c.code, c.want, errw.String())
			}
		})
	}
}

func TestARefusedPackageWaitsForAPerson(t *testing.T) {
	item := worker(t)
	t.Chdir(t.TempDir())
	try := func() int {
		var b bytes.Buffer
		return run([]string{"add", "--with", "npm", "left-pad"}, item, &b, &b, func([]string) error { return nil })
	}
	if c := try(); c != 3 {
		t.Fatalf("code %d", c)
	}
	// What nobody asked for can't be allowed, and recording the idea again keeps what was.
	if err := auto.AllowWanted("idea-1", []string{"left-pad", "other"}); err != nil {
		t.Fatal(err)
	}
	if err := auto.RecordIdea(auto.Idea{ID: "idea-1", Ready: true, Packages: []string{"zod"}, Issues: []auto.IdeaIssue{{Source: "linear", Key: "k", ID: "TK-1", PR: -1}}}); err != nil {
		t.Fatal(err)
	}
	batch, id, _ := strings.Cut(item, "/")
	if got, err := auto.Packages(batch, id); err != nil || strings.Join(got, " ") != "zod @types/bun left-pad" {
		t.Fatalf("packages %q, %v", got, err)
	}
	if c := try(); c != 0 {
		t.Fatalf("after the yes: code %d", c)
	}
}
