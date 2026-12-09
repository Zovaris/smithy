package daemon

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// imageSession starts a finished session in a fresh folder and returns the server, its local
// URL, the session id and folder.
func imageSession(t *testing.T) (*Server, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	sv, u, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	code, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	return sv, u, id, dir
}

func getImage(t *testing.T, base, id, p string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	res := do(t, "GET", base+"/v1/sessions/"+id+"/image?path="+url.QueryEscape(p), "", hdr)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, string(b)
}

func TestSessionImageUploadLandsInTheSessionFolder(t *testing.T) {
	_, u, id, _ := imageSession(t)
	body := `{"data":"` + base64.StdEncoding.EncodeToString(onePNG) + `"}`
	code, m := post(t, u+"/v1/sessions/"+id+"/images", body)
	if code != 200 {
		t.Fatalf("upload: %d %v", code, m)
	}
	p := m["path"].(string)
	if !strings.HasPrefix(p, filepath.Join(SessionsDir(), id)+string(filepath.Separator)) || filepath.Ext(p) != ".png" {
		t.Fatalf("saved at %q, not in the session folder", p)
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("saved file: %v %v", fi, err)
	}
	if code, _ := post(t, u+"/v1/sessions/"+id+"/images", `{"data":"`+base64.StdEncoding.EncodeToString([]byte("#!/bin/sh\necho hi"))+`"}`); code != 400 {
		t.Fatalf("a non-image upload: %d", code)
	}
	if code, _ := post(t, u+"/v1/sessions/nope/images", body); code != 404 {
		t.Fatalf("an unknown session: %d", code)
	}
	if res := do(t, "POST", u+"/v1/sessions/"+id+"/images", body, nil); res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	cross := map[string]string{"Authorization": auth["Authorization"], "Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}
	if res := do(t, "POST", u+"/v1/sessions/"+id+"/images", body, cross); res.StatusCode != 403 {
		t.Fatalf("cross-origin upload: %d", res.StatusCode)
	}
	big := `{"data":"` + strings.Repeat("A", imageMaxBytes/3*4+8<<10) + `"}`
	if code, _ := post(t, u+"/v1/sessions/"+id+"/images", big); code != 400 && code != 413 {
		t.Fatalf("an image over the limit: %d", code)
	}
}

func TestBroadWorkingFoldersServeNoImages(t *testing.T) {
	t.Parallel()
	home, _ := os.UserHomeDir()
	for _, d := range []string{"/", home, filepath.Dir(home), ""} {
		if !broad(d) {
			t.Errorf("%q is too wide to serve images from", d)
		}
	}
	if broad(t.TempDir()) {
		t.Error("a project folder serves its images")
	}
}

func TestSessionImageUploadFromAPairedDevice(t *testing.T) {
	sv, _, id, _ := imageSession(t)
	sv.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	rs := httptest.NewServer(sv.RemoteHandler())
	t.Cleanup(rs.Close)
	c, _ := sv.Pair.NewCode()
	tok, err := sv.Pair.Redeem(c, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	dev := map[string]string{"Authorization": "Bearer " + tok, "Origin": rs.URL}
	res := do(t, "POST", rs.URL+"/v1/sessions/"+id+"/images", `{"data":"`+base64.StdEncoding.EncodeToString(onePNG)+`"}`, dev)
	if res.StatusCode != 200 {
		t.Fatalf("a paired device uploads into the session: %d", res.StatusCode)
	}
}

func TestSessionImageServesOnlyImagesInItsFolders(t *testing.T) {
	_, u, id, dir := imageSession(t)
	in := filepath.Join(dir, "out", "chart.png")
	os.MkdirAll(filepath.Dir(in), 0o700)
	os.WriteFile(in, onePNG, 0o600)
	res, b := getImage(t, u, id, in, auth)
	if res.StatusCode != 200 || b != string(onePNG) || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("an image in the session folder: %d %q", res.StatusCode, res.Header)
	}
	sdir := filepath.Join(SessionsDir(), id)
	os.MkdirAll(sdir, 0o700)
	os.WriteFile(filepath.Join(sdir, "gen.png"), onePNG, 0o600)
	if res, _ := getImage(t, u, id, filepath.Join(sdir, "gen.png"), auth); res.StatusCode != 200 {
		t.Fatalf("an image in smithy's session folder: %d", res.StatusCode)
	}
	os.MkdirAll(PasteRoot(), 0o700)
	pd, _ := os.MkdirTemp(PasteRoot(), "run-")
	os.WriteFile(filepath.Join(pd, "paste-1.png"), onePNG, 0o600)
	if res, _ := getImage(t, u, id, filepath.Join(pd, "paste-1.png"), auth); res.StatusCode != 200 {
		t.Fatalf("a pasted image: %d", res.StatusCode)
	}

	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.png")
	os.WriteFile(secret, onePNG, 0o600)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o600)
	os.WriteFile(filepath.Join(dir, "fake.png"), []byte("<script>alert(1)</script>"), 0o600)
	os.Symlink(secret, filepath.Join(dir, "link.png"))
	os.Symlink(outside, filepath.Join(dir, "linkdir"))
	for name, p := range map[string]string{
		"outside":         secret,
		"dot-dot":         dir + "/../" + filepath.Base(outside) + "/secret.png",
		"relative":        "../secret.png",
		"symlinked file":  filepath.Join(dir, "link.png"),
		"symlinked dir":   filepath.Join(dir, "linkdir", "secret.png"),
		"not an image":    filepath.Join(dir, "notes.txt"),
		"lying extension": filepath.Join(dir, "fake.png"),
		"missing":         filepath.Join(dir, "nope.png"),
		"empty":           "",
	} {
		if res, body := getImage(t, u, id, p, auth); res.StatusCode == 200 {
			t.Errorf("%s: served %q", name, body)
		}
	}
	if res, _ := getImage(t, u, id, in, nil); res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res, _ := getImage(t, u, id, in, map[string]string{"Authorization": auth["Authorization"], "Sec-Fetch-Site": "cross-site"}); res.StatusCode != 403 {
		t.Fatalf("cross-site read: %d", res.StatusCode)
	}
	if res, _ := getImage(t, u, "nope", in, auth); res.StatusCode != 404 {
		t.Fatalf("unknown session: %d", res.StatusCode)
	}
}
