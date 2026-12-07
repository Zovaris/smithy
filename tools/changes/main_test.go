package main

import (
	"strings"
	"testing"
)

func TestParseFragment(t *testing.T) {
	t.Parallel()
	ok := "### Highlights\n\n- One thing.\n\n### Details\n\n- Tech (TK-1).\n  more\n"
	f, err := ParseFragment("TK-1.md", ok)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Sections["Highlights"]; len(got) != 1 || got[0] != "- One thing." {
		t.Fatalf("highlights: %q", got)
	}
	if got := f.Sections["Details"]; len(got) != 2 {
		t.Fatalf("details: %q", got)
	}
	bad := map[string]string{
		"empty":         "",
		"no heading":    "- text\n",
		"unknown":       "### Misc\n\n- x\n",
		"empty section": "### New\n\n### Fixed\n\n- x\n",
		"dup":           "### New\n\n- a\n\n### New\n\n- b\n",
		"not bullet":    "### New\n\nplain text\n",
		"h2":            "### New\n\n- a\n\n## v1.0.0\n",
		"order":         "### Details\n\n- a\n\n### New\n\n- b\n",
	}
	for name, text := range bad {
		if _, err := ParseFragment("x.md", text); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	for _, name := range []string{"README.md", "Bad Name.md", "x.txt", ".md"} {
		if _, err := ParseFragment(name, ok); err == nil {
			t.Errorf("%s: want a name error", name)
		}
	}
}

const header = "# Changelog\n\nintro\n\n"

func frag(t *testing.T, name, text string) Fragment {
	t.Helper()
	f, err := ParseFragment(name, text)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestReleaseIntoEmptyUnreleased(t *testing.T) {
	t.Parallel()
	cl := header + "## Unreleased\n\n## v0.29.0 — 2026-12-04\n\n### Highlights\n\n- old\n"
	fs := []Fragment{
		frag(t, "b.md", "### Fixed\n\n- fix b\n\n### Details\n\n- det b\n"),
		frag(t, "a.md", "### Highlights\n\n- hi a\n\n### New\n\n- new a\n"),
	}
	got, err := Release(cl, fs, "v0.30.0", "Desktop update", "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	want := header + "## Unreleased\n\n## v0.30.0 — 2026-12-08 — Desktop update\n\n" +
		"### Highlights\n\n- hi a\n\n### New\n\n- new a\n\n### Fixed\n\n- fix b\n\n### Details\n\n- det b\n\n" +
		"## v0.29.0 — 2026-12-04\n\n### Highlights\n\n- old\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReleaseMergesIntoExistingBlock(t *testing.T) {
	t.Parallel()
	cl := header + "## Unreleased\n\n### Highlights\n\n- h1\n\n### New\n\n- n1\n\n### Details\n\n- d1\n\n### Details\n\n- d2\n\n## v0.29.0 — 2026-12-04\n\n- old\n"
	fs := []Fragment{frag(t, "a.md", "### Highlights\n\n- h2\n\n### Fixed\n\n- f1\n\n### Details\n\n- d3\n")}
	got, err := Release(cl, fs, "v0.30.0", "", "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	want := header + "## Unreleased\n\n## v0.30.0 — 2026-12-08\n\n" +
		"### Highlights\n\n- h1\n- h2\n\n### New\n\n- n1\n\n### Fixed\n\n- f1\n\n### Details\n\n- d1\n\n### Details\n\n- d2\n- d3\n\n" +
		"## v0.29.0 — 2026-12-04\n\n- old\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReleaseErrors(t *testing.T) {
	t.Parallel()
	if _, err := Release(header, nil, "v1.0.0", "", "2026-01-01"); err == nil {
		t.Error("no Unreleased heading: want an error")
	}
	cl := header + "## Unreleased\n\n"
	if _, err := Release(cl, nil, "1.0.0", "", "2026-01-01"); err == nil {
		t.Error("bad version: want an error")
	}
	if _, err := Release(cl, nil, "v1.0.0", "", "2026-01-01"); err == nil {
		t.Error("nothing to release: want an error")
	}
}

func TestCheckDirectEdit(t *testing.T) {
	t.Parallel()
	base := header + "## Unreleased\n\n### New\n\n- a\n\n## v0.29.0 — 2026-12-04\n\n- old\n"
	if err := CheckDirect(base, base, false); err != nil {
		t.Errorf("unchanged: %v", err)
	}
	edited := strings.Replace(base, "- a\n", "- a\n- b\n", 1)
	if err := CheckDirect(base, edited, false); err == nil {
		t.Error("edited Unreleased: want an error")
	}
	if err := CheckDirect(base, edited, true); err != nil {
		t.Errorf("release commit may edit: %v", err)
	}
	tail := strings.Replace(base, "- old\n", "- old\n- typo fix\n", 1)
	if err := CheckDirect(base, tail, false); err != nil {
		t.Errorf("edit outside Unreleased: %v", err)
	}
}

func versions(ns ...string) string {
	var b strings.Builder
	for _, n := range ns {
		b.WriteString("## v0." + n + ".0 — 2026-01-01\n\n- note " + n + "\n\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func TestArchiveMovesOldVersions(t *testing.T) {
	t.Parallel()
	cl := header + "## Unreleased\n\n- keep\n\n" + versions("5", "4", "3", "2")
	oldArchive := archiveHeader + versions("1")
	gotCL, gotAr, n := Archive(cl, oldArchive, 2)
	if n != 2 {
		t.Fatalf("moved %d", n)
	}
	wantCL := header + archiveLink + "\n\n## Unreleased\n\n- keep\n\n" + versions("5", "4")
	if gotCL != wantCL {
		t.Fatalf("changelog:\n%s\nwant:\n%s", gotCL, wantCL)
	}
	if want := archiveHeader + versions("3", "2", "1"); gotAr != want {
		t.Fatalf("archive:\n%s\nwant:\n%s", gotAr, want)
	}
}

func TestArchiveCreatesFileAndIsIdempotent(t *testing.T) {
	t.Parallel()
	cl := header + "## Unreleased\n\n" + versions("3", "2", "1")
	c1, a1, n := Archive(cl, "", 2)
	if n != 1 || a1 != archiveHeader+versions("1") {
		t.Fatalf("n=%d archive:\n%s", n, a1)
	}
	c2, a2, n2 := Archive(c1, a1, 2)
	if n2 != 0 || c2 != c1 || a2 != a1 {
		t.Fatalf("second run changed things (moved %d)", n2)
	}
}

func TestReleaseThenArchiveKeepsNewestTwo(t *testing.T) {
	t.Parallel()
	cl := header + "## Unreleased\n\n" + versions("2", "1")
	out, err := Release(cl, []Fragment{frag(t, "a.md", "### New\n\n- x\n")}, "v0.3.0", "", "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	c, a, n := Archive(out, "", 2)
	if n != 1 || strings.Count(c, "\n## v") != 2 || !strings.Contains(a, "## v0.1.0") {
		t.Fatalf("n=%d\n%s\n---\n%s", n, c, a)
	}
}

func TestCheckAllowsArchiving(t *testing.T) {
	t.Parallel()
	base := header + "## Unreleased\n\n- keep\n\n" + versions("3", "2", "1")
	head, _, _ := Archive(base, "", 2)
	if err := CheckDirect(base, head, newVersion(base, head)); err != nil {
		t.Fatal(err)
	}
	if newVersion(base, head) {
		t.Fatal("archiving opens no version")
	}
}
