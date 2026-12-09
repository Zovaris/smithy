package chat

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

type fakeFiles struct {
	fakeSettings
	listed []string
	ids    []string
	offset []int
}

type folderFiles struct {
	fakeFiles
	registered []string
}

func (f *folderFiles) RegisterFolder(_ context.Context, dir string) error {
	f.registered = append(f.registered, dir)
	return nil
}

func TestChatRegistersItsFolderOnStart(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.dir = "/w/skills"
	f := &folderFiles{}
	m.cfg = f
	_ = run(m, m.registerFolder())
	if len(f.registered) != 1 || f.registered[0] != "/w/skills" {
		t.Fatalf("the chat registers its folder: %v", f.registered)
	}
}

func TestFilesWithoutSessionBrowseTheChatsFolder(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.current, m.dir = "", "/w/skills"
	f := &fakeFiles{}
	m.cfg = f
	m = cpress(typeIn(m, "/files"), ckey("enter"))
	if m.overlay != overlayFiles || len(f.ids) != 1 || f.ids[0] != api.Folder("/w/skills") {
		t.Fatalf("/files with no session reads the chat's folder: overlay %v ids %v", m.overlay, f.ids)
	}
	if out := screen(m); !strings.Contains(out, "/w/skills") {
		t.Fatalf("the title names the folder:\n%s", out)
	}
}

func (f *fakeFiles) Files(_ context.Context, id, p string) (api.FileList, error) {
	f.listed = append(f.listed, p)
	f.ids = append(f.ids, id)
	switch p {
	case "":
		return api.FileList{Entries: []api.FileEntry{{Name: "internal", Dir: true}, {Name: "main.go", Size: 40}}}, nil
	case "internal":
		return api.FileList{Path: p, Entries: []api.FileEntry{{Name: "x.go", Size: 9}}}, nil
	}
	return api.FileList{Path: p, Entries: []api.FileEntry{}}, nil
}

func (f *fakeFiles) File(_ context.Context, _, p string, offset, limit int, _ bool) (api.FileWindow, error) {
	f.offset = append(f.offset, offset)
	if p == "README.md" {
		return api.FileWindow{Path: p, Total: 3, Lines: []string{"# Title", "", "## Usage"}}, nil
	}
	if p == "internal/x.go" {
		return api.FileWindow{Path: p, Binary: true, Notice: "This is a binary file, so it is not shown."}, nil
	}
	w := api.FileWindow{Path: p, Offset: offset, Total: 5000}
	for i := offset; i < min(offset+limit, 5000); i++ {
		w.Lines = append(w.Lines, "line "+strconv.Itoa(i+1))
	}
	w.Spans = [][][2]string{{{"k", "package"}, {"", " main"}}}
	w.Lines[0] = "package main"
	return w, nil
}

func (f *fakeFiles) FileMarks(context.Context, string) (api.FileMarks, error) {
	return api.FileMarks{Marks: map[string]string{"main.go": "M", "internal/x.go": "A"}}, nil
}

func (f *fakeFiles) FileDiff(_ context.Context, _, p string) (api.FileDiff, error) {
	if p == ".env" {
		return api.FileDiff{Path: p, Hidden: true, Notice: "This file may hold secrets, so its content is hidden."}, nil
	}
	return api.FileDiff{Path: p, Diff: "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old line\n+new line\n"}, nil
}

func (f *fakeFiles) FindFiles(_ context.Context, _, q string) (api.FileFind, error) {
	if p := "internal/x.go"; strings.Contains(p, q) {
		return api.FileFind{Paths: []string{p}}, nil
	}
	return api.FileFind{Paths: []string{}}, nil
}

func TestFilesSecretDiffShowsTheNotice(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.cfg = &fakeFiles{}
	m = cpress(typeIn(m, "/files"), ckey("enter"))
	m.explorer.tabs = []*fileTab{{path: ".env", win: &api.FileWindow{Path: ".env", Hidden: true, Notice: "This file may hold secrets, so its content is hidden."}}}
	m.explorer.inFile = true
	if out := screen(m); !strings.Contains(out, "may hold secrets") {
		t.Fatalf("file notice:\n%s", out)
	}
	m = cpress(m, ckey("d"))
	if out := screen(m); !strings.Contains(out, "may hold secrets") || strings.Contains(out, "+new line") {
		t.Fatalf("diff notice:\n%s", out)
	}
}

func TestFilesExplorerBrowsesReadOnly(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	f := &fakeFiles{}
	m.cfg = f
	m = cpress(typeIn(m, "/files"), ckey("enter"))
	out := screen(m)
	for _, want := range []string{"Files", "read-only", "internal", "main.go", "M", "ctrl+p jump"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/files lacks %q:\n%s", want, out)
		}
	}
	m = cpress(m, ckey("enter"))
	if len(f.listed) != 2 || f.listed[1] != "internal" {
		t.Fatalf("expanding loads one level: %v", f.listed)
	}
	if out := screen(m); !strings.Contains(out, "x.go") || !strings.Contains(out, "•") {
		t.Fatalf("expanded folder and its changed mark:\n%s", out)
	}
	m = cpress(cpress(cpress(m, ckey("down")), ckey("down")), ckey("enter"))
	out = screen(m)
	if !strings.Contains(out, "package main") || !strings.Contains(out, "line 2") || !strings.Contains(out, "main.go M") {
		t.Fatalf("file tab:\n%s", out)
	}
	m = cpress(m, ckey("G"))
	if last := f.offset[len(f.offset)-1]; last == 0 {
		t.Fatalf("jumping to the end loads a later window: %v", f.offset)
	}
	m = cpress(m, ckey("d"))
	if out := screen(m); !strings.Contains(out, "-old line") || !strings.Contains(out, "+new line") {
		t.Fatalf("diff:\n%s", out)
	}
	if out := screen(m); !strings.Contains(out, "[ ] hunk") || !strings.Contains(out, "s split") {
		t.Fatalf("diff footer:\n%s", out)
	}
	m = cpress(m, ckey("s"))
	if out := screen(m); !strings.Contains(out, "-old line") || !strings.Contains(out, "│ +new line") {
		t.Fatalf("split diff pairs the lines:\n%s", out)
	}
	m = cpress(m, ckey("]"))
	if tb := m.explorer.tabs[m.explorer.tab]; tb.diffTop != 2 {
		t.Fatalf("] goes to the hunk: %d", tb.diffTop)
	}
	m = cpress(cpress(m, ckey("d")), ckey("g"))
	m = cpress(typeIn(cpress(m, ckey("/")), "line 30"), ckey("enter"))
	if tb := m.explorer.tabs[m.explorer.tab]; tb.top != 29 {
		t.Fatalf("/ finds the line: top %d", tb.top)
	}
	m = cpress(m, ckey("n"))
	if tb := m.explorer.tabs[m.explorer.tab]; tb.top != 299 {
		t.Fatalf("n finds the next: top %d", tb.top)
	}
	m = cpress(m, ckey("ctrl+p"))
	m = cpress(typeIn(m, "x.go"), ckey("enter"))
	if out := screen(m); !strings.Contains(out, "binary file") || !strings.Contains(out, "x.go A") {
		t.Fatalf("jump opens x.go with its notice:\n%s", out)
	}
	for _, l := range m.filesBox(make([]string, 40), 140, 40) {
		if ansi.StringWidth(l) > 140 {
			t.Fatalf("row overflows: %q", ansi.Strip(l))
		}
	}
}
