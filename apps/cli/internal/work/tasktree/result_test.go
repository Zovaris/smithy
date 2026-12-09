package tasktree

import (
	"strings"
	"testing"
)

func TestParseResult(t *testing.T) {
	ok := "done: completed\nsummary: added the parser\nsummary: tests pass\nartifacts: a.go, a_test.go\nverdict: ready\n"
	r, err := ParseResult(ok)
	if err != nil || r.Done != "completed" || len(r.Summary) != 2 || r.Artifacts != "a.go, a_test.go" || r.Verdict != "ready" {
		t.Fatalf("%+v %v", r, err)
	}
	for name, bad := range map[string]string{
		"empty":         "",
		"no done first": "summary: x\ndone: completed\n",
		"no key":        "done: completed\njust text\n",
		"six summaries": "done: completed\n" + strings.Repeat("summary: x\n", 6),
		"bad done":      "done: \n",
	} {
		if _, err := ParseResult(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestBuildResultWhenMissing(t *testing.T) {
	r := BuildResult(1, []string{"a.go"}, "it broke\n\nreally")
	if r.Done != "failed" || r.Artifacts != "a.go" || !strings.Contains(strings.Join(r.Summary, " "), "really") {
		t.Fatalf("%+v", r)
	}
	if _, err := ParseResult(r.String()); err != nil {
		t.Fatalf("built result does not parse: %v\n%s", err, r.String())
	}
	if BuildResult(0, nil, "").Done != "completed" {
		t.Fatal("exit 0 is completed")
	}
}

func TestBriefAsksForResultFile(t *testing.T) {
	b := Brief("do it", "/tmp/r.txt")
	if !strings.HasPrefix(b, "do it") || !strings.Contains(b, "$SMITHY_RESULT_FILE") || !strings.Contains(b, "done:") {
		t.Fatal(b)
	}
}
