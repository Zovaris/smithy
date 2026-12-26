package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestSessionShellRunsInTheSessionFolder(t *testing.T) {
	dir := t.TempDir()
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"hi"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("x"), 0o600)
	code, m = post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"ls; exit 3"}`)
	if code != 200 || !strings.Contains(fmt.Sprint(m["lines"]), "marker.txt") || m["code"].(float64) != 3 {
		t.Fatalf("shell: %d %v", code, m)
	}
	code, m = post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"echo out; echo bad >&2"}`)
	ls, _ := m["lines"].([]any)
	marked := 0
	for _, l := range ls {
		if x := l.(map[string]any); (x["err"] == true) == (x["text"] == "bad") {
			marked++
		}
	}
	if code != 200 || len(ls) != 2 || marked != 2 || m["took_ms"] == nil {
		t.Fatalf("stderr lines not marked: %d %v", code, m)
	}
	if code, _ := post(t, url+"/v1/sessions/nope/shell", `{"cmd":"ls"}`); code != 404 {
		t.Fatalf("unknown session: %d", code)
	}
	if code, _ := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"  "}`); code != 400 {
		t.Fatalf("empty command: %d", code)
	}
	if res := do(t, "POST", url+"/v1/sessions/"+id+"/shell", `{"cmd":"ls"}`, map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 403 {
		t.Fatalf("a tailnet login cannot run a shell: %d", res.StatusCode)
	}
}

func TestSessionShellLandsInTheTranscriptCapped(t *testing.T) {
	dir := t.TempDir()
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	_, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`","message":"hi"}`)
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	code, m := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"seq 800; echo oops >&2"}`)
	ls := m["lines"].([]any)
	text := func(i int) any { return ls[i].(map[string]any)["text"] }
	// stdout and stderr are separate pipes, so where "oops" lands among the last stdout lines
	// is up to the scheduler: check the tail as stdout in order plus one stderr line.
	if code != 200 || m["id"] == "" || m["cut"] != true || len(ls) != api.ShellMaxLines+1 || text(0) != "1" || text(249) != "250" || text(250) != "… 301 lines cut …" {
		t.Fatalf("shell: %d cut=%v lines=%d", code, m["cut"], len(m["lines"].([]any)))
	}
	var outs []any
	errs := 0
	for _, l := range ls[251:] {
		if l.(map[string]any)["err"] == true {
			errs++
			if l.(map[string]any)["text"] != "oops" {
				t.Fatalf("stderr line %v", l)
			}
			continue
		}
		outs = append(outs, l.(map[string]any)["text"])
	}
	if errs != 1 || len(outs) != 249 || outs[0] != "552" || outs[248] != "800" {
		t.Fatalf("tail: %d stderr lines, stdout %v…%v (%d)", errs, outs[0], outs[len(outs)-1], len(outs))
	}
	evs, _ := sv.st.Since(0)
	var got []ShellRun
	for _, e := range evs {
		if e.Kind == KindSessionShell && e.Session == id {
			var r ShellRun
			if json.Unmarshal(e.Data, &r) != nil {
				t.Fatalf("bad event %s", e.Data)
			}
			got = append(got, r)
		}
	}
	if len(got) != 1 || got[0].ID != m["id"] || got[0].Cmd == "" || !strings.HasSuffix(got[0].Dir, filepath.Base(dir)) || !got[0].Cut || got[0].Lines[0].Text != "1" || len(got[0].Lines) != api.ShellMaxLines+1 {
		t.Fatalf("%d events, first cut=%v", len(got), len(got) > 0 && got[0].Cut)
	}
	_, m = post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"printf '\\033[31mred\\033[0m\\r\\n' >&2"}`)
	if l := m["lines"].([]any)[0].(map[string]any); l["text"] != "red" || l["err"] != true {
		t.Fatalf("escapes kept: %v", m)
	}
}

var onePNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

func TestImagesSavedForTheNextMessage(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	body := `{"data":"` + base64.StdEncoding.EncodeToString(onePNG) + `"}`
	code, m := post(t, hs.URL+"/v1/images", body)
	if code != 200 {
		t.Fatalf("image: %d %v", code, m)
	}
	p := m["path"].(string)
	b, err := os.ReadFile(p)
	if err != nil || string(b) != string(onePNG) || filepath.Ext(p) != ".png" {
		t.Fatalf("saved %q: %v", p, err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
	if code, _ := post(t, hs.URL+"/v1/images", `{"data":"`+base64.StdEncoding.EncodeToString([]byte("not an image"))+`"}`); code != 400 {
		t.Fatalf("not an image: %d", code)
	}
	if res := do(t, "POST", hs.URL+"/v1/images", body, map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 200 {
		t.Fatalf("a phone starts a chat with an image as this machine does: %d", res.StatusCode)
	}
	if res := do(t, "POST", hs.URL+"/v1/images", body, map[string]string{LoginHeader: "me@example.com", "Origin": "https://evil.example"}); res.StatusCode != 403 {
		t.Fatalf("another site's page: %d", res.StatusCode)
	}
}

func TestServersAddPairsAndRemoves(t *testing.T) {
	t.Parallel()
	other, _ := newTest(t, filepath.Join(t.TempDir(), "o.db"))
	other.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	otherRemote := httptest.NewServer(other.RemoteHandler())
	defer otherRemote.Close()
	oc, _ := other.Pair.NewCode()

	sv, local, _ := newRemoteTest(t)
	sv.ServersFile = filepath.Join(t.TempDir(), "servers.json")
	code, m := post(t, local.URL+"/v1/servers", `{"name":"home","url":"`+otherRemote.URL+`","code":"`+oc+`"}`)
	if code != 200 || m["name"] != "home" {
		t.Fatalf("add: %d %v", code, m)
	}
	l, err := remote.Load(sv.ServersFile)
	if err != nil || len(l.Servers) != 1 || l.Servers[0].Token == "" {
		t.Fatalf("saved: %+v %v", l, err)
	}
	if code, m := post(t, local.URL+"/v1/servers", `{"name":"home2","url":"`+otherRemote.URL+`","code":"AAAA-BBBB"}`); code != 400 || !strings.Contains(m["error"].(string), "pairing refused") {
		t.Fatalf("a bad code: %d %v", code, m)
	}
	ss, _ := sv.servers()
	if len(ss) != 1 || ss[0].Name != "home" {
		t.Fatalf("the list reads the file: %+v", ss)
	}
	res := do(t, "DELETE", local.URL+"/v1/servers/home", "", auth)
	var d map[string]any
	json.NewDecoder(res.Body).Decode(&d)
	if res.StatusCode != 200 {
		t.Fatalf("remove: %d %v", res.StatusCode, d)
	}
	if l, _ := remote.Load(sv.ServersFile); len(l.Servers) != 0 {
		t.Fatalf("still saved: %+v", l)
	}
	if res := do(t, "POST", local.URL+"/v1/servers", `{"name":"x","url":"http://a","code":"c"}`, map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 403 {
		t.Fatalf("a tailnet login cannot add servers: %d", res.StatusCode)
	}
}

func TestServersJoinRenameDefaultAndPeers(t *testing.T) {
	t.Parallel()
	other, _ := newTest(t, filepath.Join(t.TempDir(), "o.db"))
	other.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	otherRemote := httptest.NewServer(other.RemoteHandler())
	defer otherRemote.Close()

	sv, local, _ := newRemoteTest(t)
	sv.ServersFile = filepath.Join(t.TempDir(), "servers.json")
	code, m := post(t, local.URL+"/v1/servers", `{"join":"`+otherRemote.URL+`"}`)
	if code != 409 || m["needs_code"] != true {
		t.Fatalf("a daemon that wants a code: %d %v", code, m)
	}
	oc, _ := other.Pair.NewCode()
	js := remote.Invite{Routes: []string{otherRemote.URL}, Code: oc, Name: "box"}.String()
	if code, m := post(t, local.URL+"/v1/servers", `{"join":"`+js+`"}`); code != 200 || m["name"] != "box" {
		t.Fatalf("join string: %d %v", code, m)
	}
	res := do(t, "PATCH", local.URL+"/v1/servers/box", `{"name":"studio","default":true}`, auth)
	if res.StatusCode != 200 {
		t.Fatalf("rename: %d", res.StatusCode)
	}
	if l, _ := remote.Load(sv.ServersFile); l.Default != "studio" || l.Servers[0].Name != "studio" {
		t.Fatalf("renamed and default: %+v", l)
	}
	var list struct{ Default string }
	json.NewDecoder(do(t, "GET", local.URL+"/v1/servers", "", auth).Body).Decode(&list)
	if list.Default != "studio" {
		t.Fatalf("the list names the default: %+v", list)
	}
	if res := do(t, "PATCH", local.URL+"/v1/servers/local", `{"default":true}`, auth); res.StatusCode != 200 {
		t.Fatalf("local default: %d", res.StatusCode)
	}
	if l, _ := remote.Load(sv.ServersFile); l.Default != "" {
		t.Fatalf("local is the default again: %+v", l)
	}
	if res := do(t, "PATCH", local.URL+"/v1/servers/nope", `{"default":true}`, auth); res.StatusCode != 404 {
		t.Fatalf("unknown server: %d", res.StatusCode)
	}
	sv.Peers = func(context.Context) ([]remote.Found, error) {
		return []remote.Found{{Host: "studio", URL: otherRemote.URL}, {Host: "lab", URL: "https://lab.ts.net"}}, nil
	}
	var p struct{ Peers []remote.Found }
	json.NewDecoder(do(t, "GET", local.URL+"/v1/peers", "", auth).Body).Decode(&p)
	if len(p.Peers) != 1 || p.Peers[0].Host != "lab" {
		t.Fatalf("saved peers are left out: %+v", p)
	}
	if res := do(t, "GET", local.URL+"/v1/peers", "", map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 403 && res.StatusCode != 401 {
		t.Fatalf("a tailnet login cannot list peers: %d", res.StatusCode)
	}
}

func TestPairCodeComesWithAJoinStringAndQR(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	var b struct {
		Code, Join string
		QR         []string
	}
	json.NewDecoder(do(t, "POST", local.URL+"/v1/pair/code", "{}", auth).Body).Decode(&b)
	if b.Code == "" || b.Join != "" {
		t.Fatalf("no route: the code alone: %+v", b)
	}
	sv.Reach = func(context.Context) remote.Invite {
		return remote.Invite{Routes: []string{"https://box.tail1.ts.net"}, ID: "abc", Name: "box"}
	}
	json.NewDecoder(do(t, "POST", local.URL+"/v1/pair/code", "{}", auth).Body).Decode(&b)
	if b.Join != "smithy://pair/"+b.Code+"/abc/box/https://box.tail1.ts.net" || len(b.QR) < 21 || len(b.QR[0]) != len(b.QR) {
		t.Fatalf("join and qr: %+v", b)
	}
}

func TestPastedImagesLiveUnderHomeAndAreRemoved(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	code, m := post(t, hs.URL+"/v1/images", `{"data":"`+base64.StdEncoding.EncodeToString(onePNG)+`"}`)
	if code != 200 {
		t.Fatalf("image: %d %v", code, m)
	}
	p := m["path"].(string)
	if !strings.HasPrefix(p, PasteRoot()+string(filepath.Separator)) {
		t.Fatalf("paste %q is not under %q", p, PasteRoot())
	}
	sv.ClosePastes()
	if _, err := os.Stat(filepath.Dir(p)); !os.IsNotExist(err) {
		t.Fatalf("paste dir kept after the daemon ends: %v", err)
	}
}

func TestSweepPastesRemovesStaleDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old, fresh := filepath.Join(root, "old"), filepath.Join(root, "fresh")
	os.MkdirAll(old, 0o700)
	os.MkdirAll(fresh, 0o700)
	os.WriteFile(filepath.Join(old, "paste-1.png"), onePNG, 0o600)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	SweepPastes(root, 24*time.Hour)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("stale paste dir kept: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh paste dir removed: %v", err)
	}
}

func TestAnImageAddedBeforeTheChatGoesWithIt(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	add := func() string {
		_, m := post(t, hs.URL+"/v1/images", `{"data":"`+base64.StdEncoding.EncodeToString(onePNG)+`"}`)
		return m["path"].(string)
	}
	p, left := add(), add()
	s, err := sv.StartSession("claude", t.TempDir(), "What is this?\n\nAttached images:\n"+p, "me")
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "What is this?" {
		t.Errorf("title %q", s.Title)
	}
	own := filepath.Join(SessionsDir(), s.ID, "images")
	if _, err := os.Stat(filepath.Join(own, filepath.Base(p))); err != nil {
		t.Error(err)
	}
	if got := sv.takePastes(s.ID, "And this?\n"+left+"\n/etc/hosts"); got != "And this?\n"+filepath.Join(own, filepath.Base(left))+"\n/etc/hosts" {
		t.Errorf("a later message: %q", got)
	}
	if got := sv.takePastes(s.ID, "Again\n"+p); got != "Again\n"+p {
		t.Errorf("one taken already: %q", got)
	}
}
