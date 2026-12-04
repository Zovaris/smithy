package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodeHighlightsIntoClassedLines(t *testing.T) {
	var out, errb bytes.Buffer
	src := "package main\n\n// hi\nfunc main() { x := \"s\" }\n"
	if c := run([]string{"--code", "a.go"}, strings.NewReader(src), &out, &errb); c != 0 {
		t.Fatalf("exit %d %s", c, errb.String())
	}
	var lines [][][2]string
	if err := json.Unmarshal(out.Bytes(), &lines); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4: %v", len(lines), lines)
	}
	has := func(l int, class, text string) bool {
		for _, s := range lines[l] {
			if s[0] == class && strings.Contains(s[1], text) {
				return true
			}
		}
		return false
	}
	if !has(0, "k", "package") || !has(2, "c", "// hi") || !has(3, "f", "main") || !has(3, "s", `"s"`) {
		t.Fatalf("classes wrong: %v", lines)
	}
	var joined []string
	for _, l := range lines {
		var b strings.Builder
		for _, s := range l {
			b.WriteString(s[1])
		}
		joined = append(joined, b.String())
	}
	if strings.Join(joined, "\n")+"\n" != src {
		t.Fatalf("text not preserved: %q", joined)
	}
}

func TestCodeUnknownLanguageExits3(t *testing.T) {
	var out, errb bytes.Buffer
	if c := run([]string{"--code", "notes.zzunknown"}, strings.NewReader("x"), &out, &errb); c != 3 {
		t.Fatalf("exit %d, want 3", c)
	}
}
