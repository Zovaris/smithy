package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func noCIRepo(t *testing.T, on bool) (dir, head string) {
	t.Helper()
	dir = t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "t@t")
	gitIn(t, dir, "config", "user.name", "t")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	head = gitIn(t, dir, "rev-parse", "HEAD")
	cfg := filepath.Join(t.TempDir(), "config.json")
	v := "false"
	if on {
		v = "true"
	}
	os.WriteFile(cfg, []byte(`{"ci":{"none":`+v+`}}`), 0o644)
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", t.TempDir())
	return dir, head
}

func receipt(t *testing.T, dir, line string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, ".smelt"), 0o755)
	f, _ := os.OpenFile(filepath.Join(dir, ".smelt", "receipts.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	f.WriteString(line + "\n")
	f.Close()
}

func TestNoCIOffKeepsChecksStrict(t *testing.T) {
	dir, head := noCIRepo(t, false)
	receipt(t, dir, `{"commit":"`+head+`","exit":0}`)
	if c := WithNoCI(Evaluate(nil, nil), dir, head); c.State != "none" || c.Why != "no checks yet" {
		t.Fatalf("default must stay strict: %+v", c)
	}
}

func TestNoCIUsesAFreshPassingReceiptForHead(t *testing.T) {
	dir, head := noCIRepo(t, true)
	if c := WithNoCI(Evaluate(nil, nil), dir, head); c.State != "pending" || !strings.Contains(c.Why, "no passing test receipt") {
		t.Fatalf("no receipt: %+v", c)
	}
	receipt(t, dir, `{"commit":"`+head+`","exit":1}`)
	receipt(t, dir, `{"commit":"`+head+`","exit":0,"dirty":true}`)
	receipt(t, dir, `{"commit":"`+head+`","exit":0,"no_tests":true}`)
	receipt(t, dir, `{"commit":"0000000","exit":0}`)
	if c := WithNoCI(Evaluate(nil, nil), dir, head); c.State != "pending" {
		t.Fatalf("failing, dirty, empty or other-commit receipts are not green: %+v", c)
	}
	receipt(t, dir, `{"commit":"`+head+`","exit":0}`)
	if c := WithNoCI(Evaluate(nil, nil), dir, head); c.State != "green" {
		t.Fatalf("passing receipt on head: %+v", c)
	}
}

func TestVerifyAndMergeHonourNoCI(t *testing.T) {
	dir, head := noCIRepo(t, true)
	gitIn(t, dir, "branch", "-q", "b")
	js := `{"url":"u","state":"OPEN","headRefOid":"` + head + `","mergeable":"MERGEABLE","isDraft":false,"statusCheckRollup":[]}`
	bin := t.TempDir()
	testkit.Exe(filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+js+"'\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Chdir(dir)
	if c := VerifyMain([]string{dir, "b", "5"}); c != 1 {
		t.Fatalf("no receipt: exit %d", c)
	}
	if why, _, _ := mergeBlock("5", dir); !strings.Contains(why, "no passing test receipt") {
		t.Fatalf("merge without receipt: %q", why)
	}
	receipt(t, dir, `{"commit":"`+head+`","exit":0}`)
	if c := VerifyMain([]string{dir, "b", "5"}); c != 0 {
		t.Fatalf("passing receipt: exit %d", c)
	}
	if why, _, _ := mergeBlock("5", dir); why != "" {
		t.Fatalf("merge with receipt blocked: %q", why)
	}
}

func TestOnlyAProjectWithoutChecksMergesUnchecked(t *testing.T) {
	old := Grace
	t.Cleanup(func() { Grace = old })
	for _, c := range []struct {
		name, rollup string
		noCI, fresh  bool
		why          string
		none         bool
	}{
		{"no checks", "", false, false, "no checks yet", true},
		{"just pushed", "", false, true, "no checks yet", false},
		{"ci.none", "", true, true, "no passing test receipt", true},
		{"red", `{"name":"test","status":"COMPLETED","conclusion":"FAILURE"}`, false, false, "checks red: test", false},
		{"red with ci.none", `{"name":"test","status":"COMPLETED","conclusion":"FAILURE"}`, true, false, "pending", false},
		{"running", `{"name":"test","status":"IN_PROGRESS"}`, false, false, "checks running", false},
		{"green", `{"name":"test","status":"COMPLETED","conclusion":"SUCCESS"}`, false, false, "", false},
	} {
		dir, head := noCIRepo(t, c.noCI)
		if Grace = 0; c.fresh {
			Grace = old
		}
		js := `{"url":"u","state":"OPEN","headRefOid":"` + head + `","statusCheckRollup":[` + c.rollup + `]}`
		bin := t.TempDir()
		testkit.Exe(filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+js+"'\n")
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		if why, none := MergeBlockUnchecked("5", dir); !strings.Contains(why, c.why) || (why == "") != (c.why == "") || none != c.none {
			t.Errorf("%s: %q unchecked=%v", c.name, why, none)
		}
	}
}
