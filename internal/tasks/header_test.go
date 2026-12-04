package tasks

import (
	"reflect"
	"testing"
)

func TestHeaderSplitsTitleFieldsAndBody(t *testing.T) {
	title, fields, body := Header("# 01 · TK-1 login page\nStatus: todo\nBlocked by: none\nPR: https://github.com/o/r/pull/7\n\n## What\nA page.\nNote: not a header.\n")
	if title != "01 · TK-1 login page" {
		t.Fatalf("title %q", title)
	}
	want := [][2]string{{"Status", "todo"}, {"Blocked by", "none"}, {"PR", "https://github.com/o/r/pull/7"}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields %q", fields)
	}
	if body != "## What\nA page.\nNote: not a header.\n" {
		t.Fatalf("body %q", body)
	}
}

func TestHeaderLeavesAFileWithoutOneAlone(t *testing.T) {
	src := "# Spec\n\nWhy: this is prose, after a blank line.\n"
	title, fields, body := Header(src)
	if title != "Spec" || fields != nil || body != "Why: this is prose, after a blank line.\n" {
		t.Fatalf("%q %q %q", title, fields, body)
	}
	if title, fields, body = Header("no heading\nStatus: x\n"); title != "" || fields != nil || body != "no heading\nStatus: x\n" {
		t.Fatalf("%q %q %q", title, fields, body)
	}
}
