package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"charm.land/glamour/v2"
)

func TestRendersLikeGlamour(t *testing.T) {
	src := "# Plan\n\nSome **bold** text and a [link](http://x.example).\n\n- one\n- two\n"
	for _, style := range []string{"dark", "light", "ascii"} {
		r, err := glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(60))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := r.Render(src)
		var out, errb bytes.Buffer
		if c := run([]string{"--style", style, "--width", "60"}, strings.NewReader(src), &out, &errb); c != 0 {
			t.Fatalf("%s: exit %d %s", style, c, errb.String())
		}
		if out.String() != want {
			t.Fatalf("%s: output differs from glamour", style)
		}
	}
}

func TestReleaseBuildsTheHelperForEveryTarget(t *testing.T) {
	b, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`-o "$md" ./cmd/smithy-md`, `md="dist/smithy-md-$os-$arch"`, `gzip -9 "$out" "$md"`, "subject-path: 'dist/smithy-*'"} {
		if !strings.Contains(s, want) {
			t.Errorf("release.yml lacks %q", want)
		}
	}
}

func TestRejectsBadFlags(t *testing.T) {
	for _, a := range [][]string{{"--style", "neon"}, {"--width", "0"}, {"--nope"}} {
		var out, errb bytes.Buffer
		if c := run(a, strings.NewReader("x"), &out, &errb); c != 2 || out.Len() != 0 {
			t.Fatalf("%v: exit %d", a, c)
		}
	}
}
