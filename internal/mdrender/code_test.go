package mdrender

import (
	"errors"
	"testing"
)

func TestHighlightParsesTheHelpersSpans(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `[ "$1 $2" = "--code a.go" ] || exit 9; cat >/dev/null; echo '[[["k","package"],["", " x"]]]'`)
	t.Setenv("SMITHY_MD", "")
	got, err := Highlight(dir, "sub/dir/a.go", "package x\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0][0] != (Span{"k", "package"}) || got[0][1] != (Span{"", " x"}) {
		t.Fatalf("got %v", got)
	}
}

func TestHighlightUnknownLanguageIsErrNoLexer(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `exit 3`)
	t.Setenv("SMITHY_MD", "")
	if _, err := Highlight(dir, "a.zz", "x"); !errors.Is(err, ErrNoLexer) {
		t.Fatalf("err = %v", err)
	}
}

func TestHighlightFailsWithoutHelper(t *testing.T) {
	t.Setenv("SMITHY_MD", "off")
	if _, err := Highlight(t.TempDir(), "a.go", "x"); err == nil {
		t.Fatal("want an error")
	}
}
