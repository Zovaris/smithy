package main

import (
	"bytes"
	"encoding/json"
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

func TestThemeColorsTheOutput(t *testing.T) {
	src := "# Plan\n\n## Steps\n\nSome **bold** and `code` and a [link](http://x.example).\n\n```sh\nsmithy warden status\n```\n"
	for _, dark := range []string{"true", "false"} {
		theme := `{"dark":` + dark + `,"accent":"#F2762E","text":"#B4C0CE","strong":"#E6EDF5","muted":"#8593A6","info":"#6CB6FF","on_accent":"#0E1116","code_bg":"#1A212B","rule":"#2C3746"}`
		var out, errb bytes.Buffer
		if c := run([]string{"--width", "60", "--theme", theme}, strings.NewReader(src), &out, &errb); c != 0 {
			t.Fatalf("exit %d %s", c, errb.String())
		}
		s := out.String()
		for _, want := range []string{"38;2;242;118;46", "48;2;242;118;46", "38;2;180;192;206", "38;2;108;182;255", "48;2;26;33;43", "38;2;180;192;206msmithy"} {
			if !strings.Contains(s, want) {
				t.Fatalf("dark=%s: missing %s in %q", dark, want, s)
			}
		}
	}
}

func TestThemeColoursTableRules(t *testing.T) {
	src := "| a | b |\n|---|---|\n| 1 | 2 |\n"
	for _, dark := range []string{"true", "false"} {
		theme := `{"dark":` + dark + `,"text":"#2C3746","table_rule":"#75808F"}`
		var out, errb bytes.Buffer
		if c := run([]string{"--width", "40", "--theme", theme}, strings.NewReader(src), &out, &errb); c != 0 {
			t.Fatalf("exit %d %s", c, errb.String())
		}
		if !strings.Contains(out.String(), "38;2;117;128;143") {
			t.Fatalf("dark=%s: table rules lack the theme colour: %q", dark, out.String())
		}
	}
}

func TestReleaseBuildsTheHelperForEveryTarget(t *testing.T) {
	for file, wants := range map[string][]string{
		"../../../../tools/scripts/release-build.sh": {`-o "$d/smithy-md$x" ./apps/cli/cmd/smithy-md`, `files="smithy$x smithy-md$x smithy-ai$x rg$x LICENSE ripgrep-LICENSE.txt"`},
		"../../../../.github/workflows/release.yml":  {"tools/scripts/release-build.sh", "subject-path: 'dist/smithy-*'"},
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}

func TestBatchRendersEachDocLikeOneRun(t *testing.T) {
	docs := []string{"# One\n\n**a**\n", "- x\n- y\n", ""}
	in, _ := json.Marshal(docs)
	var out, errb bytes.Buffer
	if c := run([]string{"--style", "dark", "--width", "50", "--batch"}, bytes.NewReader(in), &out, &errb); c != 0 {
		t.Fatalf("exit %d %s", c, errb.String())
	}
	var got []string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got) != len(docs) {
		t.Fatalf("got %q (%v)", out.String(), err)
	}
	for i, d := range docs {
		var one bytes.Buffer
		run([]string{"--style", "dark", "--width", "50"}, strings.NewReader(d), &one, &errb)
		if got[i] != one.String() {
			t.Fatalf("doc %d differs: %q vs %q", i, got[i], one.String())
		}
	}
	if c := run([]string{"--batch"}, strings.NewReader("not json"), &out, &errb); c != 1 {
		t.Fatalf("bad batch input: exit %d", c)
	}
}

func TestThemeHeadingsHaveNoHashes(t *testing.T) {
	src := "# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six\n"
	for _, dark := range []string{"true", "false"} {
		theme := `{"dark":` + dark + `,"accent":"#F2762E","text":"#B4C0CE","strong":"#E6EDF5","on_accent":"#0E1116"}`
		var out, errb bytes.Buffer
		if c := run([]string{"--width", "60", "--theme", theme}, strings.NewReader(src), &out, &errb); c != 0 {
			t.Fatalf("exit %d %s", c, errb.String())
		}
		if strings.Contains(out.String(), "#") {
			t.Fatalf("dark=%s: heading markers left in %q", dark, out.String())
		}
		for _, w := range []string{"Two", "Three", "Six", ";1mTwo"} {
			if !strings.Contains(out.String(), w) {
				t.Fatalf("dark=%s: missing %q", dark, w)
			}
		}
	}
}

func TestRejectsBadFlags(t *testing.T) {
	for _, a := range [][]string{{"--style", "neon"}, {"--width", "0"}, {"--nope"}, {"--theme", "{"}} {
		var out, errb bytes.Buffer
		if c := run(a, strings.NewReader("x"), &out, &errb); c != 2 || out.Len() != 0 {
			t.Fatalf("%v: exit %d", a, c)
		}
	}
}
