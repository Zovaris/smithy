package daemon

import (
	"net/url"
	"path/filepath"
	"testing"
)

func TestFilesForAFolderWithoutSession(t *testing.T) {
	u, _, _ := filesTest(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "here.txt"), "x")
	var l FileList
	if c := getJSONAt(t, u+"/v1/sessions/-/files?dir="+url.QueryEscape(dir), &l); c != 200 || len(l.Entries) != 1 || l.Entries[0].Name != "here.txt" {
		t.Fatalf("folder: %d %+v", c, l.Entries)
	}
	for _, bad := range []string{"", "relative/dir", "/", filepath.Join(dir, "here.txt"), filepath.Join(dir, "missing"), dir + "/../" + filepath.Base(dir)} {
		if c := getJSONAt(t, u+"/v1/sessions/-/files?dir="+url.QueryEscape(bad), nil); c == 200 {
			t.Fatalf("%q: accepted", bad)
		}
	}
	var pr PRView
	if c := getJSONAt(t, u+"/v1/sessions/-/pr?dir="+url.QueryEscape(dir), &pr); c != 200 || pr.Notice == "" {
		t.Fatalf("pr: %d %+v", c, pr)
	}
}
