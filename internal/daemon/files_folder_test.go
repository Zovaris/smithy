package daemon

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func folderURL(u, dir string) string { return u + "/v1/sessions/-/files?dir=" + url.QueryEscape(dir) }

func TestFilesForAFolderOnlyWhenTheDaemonKnowsIt(t *testing.T) {
	u, _, sessDir := filesTest(t)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	write(t, filepath.Join(dir, "here.txt"), "x")
	write(t, filepath.Join(dir, "sub", "deep.txt"), "x")
	write(t, filepath.Join(sessDir, "inner", "s.txt"), "x")
	link := filepath.Join(sessDir, "escape")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "relative/dir", "/", dir, filepath.Join(dir, "sub"), link, sessDir + "/../" + filepath.Base(dir), filepath.Join(dir, "here.txt")} {
		if c := getJSONAt(t, folderURL(u, bad), nil); c != 403 {
			t.Fatalf("%q: %d, want 403", bad, c)
		}
	}
	var l FileList
	if c := getJSONAt(t, folderURL(u, filepath.Join(sessDir, "inner")), &l); c != 200 || len(l.Entries) != 1 {
		t.Fatalf("a session folder's subfolder: %d %+v", c, l.Entries)
	}
	if _, err := AddProject(dir, false); err != nil {
		t.Fatal(err)
	}
	if c := getJSONAt(t, folderURL(u, dir), &l); c != 200 || len(l.Entries) != 2 {
		t.Fatalf("a saved project: %d %+v", c, l.Entries)
	}
	if c := getJSONAt(t, folderURL(u, filepath.Join(dir, "sub")), &l); c != 200 || len(l.Entries) != 1 || l.Entries[0].Name != "deep.txt" {
		t.Fatalf("a project's subfolder: %d %+v", c, l.Entries)
	}
	var pr PRView
	if c := getJSONAt(t, u+"/v1/sessions/-/pr?dir="+url.QueryEscape(dir), &pr); c != 200 || pr.Notice == "" {
		t.Fatalf("pr: %d %+v", c, pr)
	}
}

func TestOnlyALocalClientRegistersItsFolder(t *testing.T) {
	u, _, _ := filesTest(t)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	write(t, filepath.Join(dir, "a.txt"), "x")
	if c := getJSONAt(t, folderURL(u, dir), nil); c != 403 {
		t.Fatalf("unregistered: %d", c)
	}
	res := do(t, "POST", u+"/v1/folders", `{"dir":"`+dir+`"}`, auth)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("local register: %d", res.StatusCode)
	}
	if c := getJSONAt(t, folderURL(u, dir), nil); c != 200 {
		t.Fatalf("registered: %d", c)
	}
	sv := &Server{}
	for _, r := range []*http.Request{
		remoteReq("evil.ts.net", "127.0.0.1:5000", dir),
		remoteReq("127.0.0.1:7477", "100.64.0.9:5000", dir),
	} {
		w := httptest.NewRecorder()
		sv.registerFolder(w, r)
		if w.Code != 403 {
			t.Fatalf("remote %s from %s: %d", r.Host, r.RemoteAddr, w.Code)
		}
	}
	if len(sv.folders) != 0 {
		t.Fatalf("a remote client registered %v", sv.folders)
	}
}

func remoteReq(host, remote, dir string) *http.Request {
	r := httptest.NewRequest("POST", "/v1/folders", strings.NewReader(`{"dir":"`+dir+`"}`))
	r.Host, r.RemoteAddr = host, remote
	return r
}
