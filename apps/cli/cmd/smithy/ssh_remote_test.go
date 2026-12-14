package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// TestSSHRemoteServer runs a hub daemon that reaches a second daemon over a real ssh link: a
// throwaway sshd on a free loopback port with temp host and client keys, and ssh run with its
// own config (-F) through SMITHY_SSH, so ~/.ssh is never read. It joins the remote with an
// ssh:// URL, then checks the hub's server list, its API proxy (a read and a write), the
// /v1/live socket through the proxy, and the API client's own live channel over ssh.
func TestSSHRemoteServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ssh remote test: no sshd on Windows")
	}
	// SMITHY_REQUIRE_SSH (CI) turns every skip below into a failure.
	skip := t.Skipf
	if os.Getenv("SMITHY_REQUIRE_SSH") != "" {
		skip = t.Fatalf
	}
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		if _, serr := os.Stat("/usr/sbin/sshd"); serr != nil {
			skip("ssh remote test skipped: no sshd (install openssh-server)")
		}
		sshd = "/usr/sbin/sshd"
	}
	for _, b := range []string{"ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(b); err != nil {
			skip("ssh remote test skipped: no %s on PATH", b)
		}
	}
	me, err := user.Current()
	if err != nil {
		skip("ssh remote test skipped: no current user")
	}
	root := t.TempDir()
	w := func(name, body string, mode os.FileMode) string {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, k := range []string{"host_key", "client_key"} {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(root, k)).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
	}
	pub := func(k string) string {
		b, err := os.ReadFile(filepath.Join(root, k+".pub"))
		if err != nil {
			t.Fatal(err)
		}
		f := strings.Fields(string(b))
		return f[0] + " " + f[1]
	}
	sshPort, remotePort, hubPort := freePort(t), freePort(t), freePort(t)

	// The remote machine: its own home, and smithy first on the PATH ssh commands get.
	rhome := filepath.Join(root, "remote")
	rbin := filepath.Join(rhome, "bin")
	if err := os.MkdirAll(rbin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, filepath.Join(rbin, "smithy")); err != nil {
		t.Fatal(err)
	}
	// A stand-in agent CLI: a daemon needs one to start, and nothing here runs it.
	w("remote/bin/claude", "#!/bin/sh\necho 'claude 2.0.0 (stand-in)'\n", 0o755)
	renv := []string{
		"HOME=" + rhome,
		"SMITHY_HOME=" + filepath.Join(rhome, ".smithy"),
		"SMITHY_CONFIG=" + filepath.Join(rhome, "config.json"),
		"WARDEN_HOME=" + filepath.Join(rhome, "warden"),
		"PATH=" + rbin + ":/usr/bin:/bin",
	}
	// sshd runs the command through the login shell, whose startup files may set PATH; the forced
	// command puts the remote's environment back, then runs what the client asked for.
	var force strings.Builder
	force.WriteString("#!/bin/sh\n")
	for _, e := range renv {
		k, v, _ := strings.Cut(e, "=")
		fmt.Fprintf(&force, "export %s=%q\n", k, v)
	}
	force.WriteString("exec /bin/sh -c \"$SSH_ORIGINAL_COMMAND\"\n")
	forceSh := w("force.sh", force.String(), 0o755)
	w("authorized_keys", pub("client_key")+"\n", 0o600)
	cfg := w("sshd_config", strings.Join([]string{
		"Port " + strconv.Itoa(sshPort),
		"ListenAddress 127.0.0.1",
		"HostKey " + filepath.Join(root, "host_key"),
		"PidFile " + filepath.Join(root, "sshd.pid"),
		"AuthorizedKeysFile " + filepath.Join(root, "authorized_keys"),
		"StrictModes no",
		"UsePAM no",
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"PubkeyAuthentication yes",
		"AllowUsers " + me.Username,
		"ForceCommand " + forceSh,
		"Subsystem sftp none",
	}, "\n")+"\n", 0o600)
	if out, err := exec.Command(sshd, "-t", "-f", cfg).CombinedOutput(); err != nil {
		skip("ssh remote test skipped: sshd rejects a user config here: %v\n%s", err, out)
	}
	var sshdLog bytes.Buffer
	sd := exec.Command(sshd, "-D", "-e", "-f", cfg)
	sd.Stderr = &sshdLog
	if err := sd.Start(); err != nil {
		skip("ssh remote test skipped: cannot start sshd: %v", err)
	}
	t.Cleanup(func() {
		_ = sd.Process.Kill()
		_ = sd.Wait()
		if t.Failed() {
			t.Logf("sshd log:\n%s", sshdLog.String())
		}
	})
	waitListen(t, sshPort)

	// The client side: ssh with only this test's key, known host and config.
	w("known_hosts", fmt.Sprintf("[127.0.0.1]:%d %s\n", sshPort, pub("host_key")), 0o600)
	sshCfg := w("ssh_config", strings.Join([]string{
		"Host *",
		"  IdentityFile " + filepath.Join(root, "client_key"),
		"  IdentitiesOnly yes",
		"  IdentityAgent none",
		"  UserKnownHostsFile " + filepath.Join(root, "known_hosts"),
		"  GlobalKnownHostsFile /dev/null",
		"  StrictHostKeyChecking yes",
		"  ControlMaster no",
		"  ControlPath none",
	}, "\n")+"\n", 0o600)
	sshPath, _ := exec.LookPath("ssh")
	wrapper := w("ssh-wrapper", fmt.Sprintf("#!/bin/sh\nexec %q -F %q \"$@\"\n", sshPath, sshCfg), 0o755)
	t.Setenv("SMITHY_SSH", wrapper)

	hhome := filepath.Join(root, "hub")
	henv := []string{
		"HOME=" + hhome,
		"SMITHY_HOME=" + filepath.Join(hhome, ".smithy"),
		"SMITHY_CONFIG=" + filepath.Join(hhome, "config.json"),
		"WARDEN_HOME=" + filepath.Join(hhome, "warden"),
		"PATH=" + rbin + ":/usr/bin:/bin",
		"SMITHY_SSH=" + wrapper,
	}
	if err := os.MkdirAll(hhome, 0o755); err != nil {
		t.Fatal(err)
	}

	startDaemon := func(env []string, port int) (base, token string) {
		t.Helper()
		if _, e, code := run(t, root, env, "daemon", "--bg", "--port", strconv.Itoa(port), "--mode", "linger", "--linger", "10m"); code != 0 {
			log, _ := os.ReadFile(filepath.Join(strings.TrimPrefix(env[1], "SMITHY_HOME="), "daemon.log"))
			t.Fatalf("daemon --bg on %d: exit %d\n%s\n%s", port, code, e, log)
		}
		t.Cleanup(func() { run(t, root, env, "stop") })
		out, e, code := run(t, root, env, "web")
		if code != 0 {
			t.Fatalf("smithy web: exit %d\n%s", code, e)
		}
		_, token, ok := strings.Cut(strings.TrimSpace(out), "token=")
		if !ok {
			t.Fatalf("smithy web printed no token: %q", out)
		}
		return "http://127.0.0.1:" + strconv.Itoa(port), token
	}
	rbase, rtok := startDaemon(renv, remotePort)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var hello struct{ ID string }
	getJSON(t, rbase+"/v1/hello", rtok, &hello)

	sshURL := fmt.Sprintf("ssh://%s@127.0.0.1:%d", me.Username, sshPort)
	out, e, code := run(t, root, henv, "join", sshURL)
	if code != 0 || !strings.Contains(out, "paired over ssh") {
		t.Fatalf("smithy join %s: exit %d\n%s%s", sshURL, code, out, e)
	}
	l, err := remote.Load(filepath.Join(hhome, ".smithy", "servers.json"))
	if err != nil || len(l.Servers) != 1 {
		t.Fatalf("servers.json after join: %+v, %v", l, err)
	}
	saved := l.Servers[0]
	if saved.URL != sshURL || saved.Token == "" || l.Default != saved.Name {
		t.Fatalf("saved server: %+v (default %q), want %s with a device token as the default", saved, l.Default, sshURL)
	}
	name := url.PathEscape(saved.Name)

	hbase, htok := startDaemon(henv, hubPort)

	t.Run("server list probes over ssh", func(t *testing.T) {
		var res struct {
			Servers []struct {
				Name, URL, ID, Version, Error string
				Online                        bool
			}
		}
		getJSON(t, hbase+"/v1/servers", htok, &res)
		if len(res.Servers) != 1 {
			t.Fatalf("servers: %+v", res.Servers)
		}
		s := res.Servers[0]
		if !s.Online || s.ID != hello.ID || s.URL != sshURL || s.Error != "" {
			t.Fatalf("server row %+v, want online with id %s", s, hello.ID)
		}
	})

	rc := &api.Client{Base: rbase, Token: rtok}
	if err := rc.Ask(ctx, "ask:ssh-d1", "Ship over ssh?", []string{"yes", "no"}); err != nil {
		t.Fatal(err)
	}

	t.Run("proxy reads and writes", func(t *testing.T) {
		var st struct {
			LastSeq int64 `json:"last_seq"`
		}
		getJSON(t, hbase+"/v1/servers/"+name+"/v1/state", htok, &st)
		if st.LastSeq == 0 {
			t.Fatal("remote state through the proxy has no events")
		}
		if err := rc.Ask(ctx, "ask:ssh-d2", "Answer through the hub?", []string{"yes", "no"}); err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequestWithContext(ctx, "POST", hbase+"/v1/servers/"+name+"/v1/decisions", strings.NewReader(`{"id":"ask:ssh-d2","answer":"yes"}`))
		req.Header.Set("Authorization", "Bearer "+htok)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("answer through the proxy: %d %s", res.StatusCode, b)
		}
		d, err := rc.Decision(ctx, "ask:ssh-d2")
		if err != nil || d.Outcome == nil || d.Outcome.Answer != "yes" {
			t.Fatalf("remote decision after the proxied answer: %+v, %v", d, err)
		}
	})

	t.Run("live socket through the proxy", func(t *testing.T) {
		u, _ := url.Parse(strings.Replace(hbase, "http", "ws", 1) + "/v1/servers/" + name + "/v1/live?ticket=" + liveTicket(t, hbase, htok))
		c, err := wsframe.Dial(ctx, u, nil)
		if err != nil {
			t.Fatalf("live through the proxy: %v", err)
		}
		defer c.Close()
		if err := c.WriteText([]byte(`{"id":1,"method":"subscribe","params":{"topics":["events"],"since":{"events":0}}}`)); err != nil {
			t.Fatal(err)
		}
		liveUntil(t, c, `"ask:ssh-d1"`)
		// A new event arrives while the socket is open, not only as backlog.
		if err := rc.Ask(ctx, "ask:ssh-d3", "Pushed live?", []string{"yes"}); err != nil {
			t.Fatal(err)
		}
		liveUntil(t, c, `"ask:ssh-d3"`)
	})

	t.Run("api client live over ssh", func(t *testing.T) {
		fctx, stop := context.WithTimeout(ctx, 30*time.Second)
		defer stop()
		ch := make(chan api.ClientMsg, 64)
		go (&api.Client{Base: saved.URL, Token: saved.Token}).Follow(fctx, 0, ch)
		connected, ids := false, map[string]bool{}
		for !connected || !ids["ask:ssh-d4"] {
			select {
			case <-fctx.Done():
				t.Fatalf("Follow over ssh: connected %v, saw %v", connected, ids)
			case m := <-ch:
				switch {
				case m.Err != nil:
					t.Fatalf("Follow over ssh: %v", m.Err)
				case m.Connected:
					connected = true
					if err := rc.Ask(ctx, "ask:ssh-d4", "Seen by the client?", []string{"yes"}); err != nil {
						t.Fatal(err)
					}
				case m.Event != nil && m.Event.Kind == "decision_asked":
					var d struct{ ID string }
					_ = json.Unmarshal(m.Event.Data, &d)
					ids[d.ID] = true
				}
			}
		}
		if !ids["ask:ssh-d1"] {
			t.Errorf("Follow from 0 missed the backlog: %v", ids)
		}
	})
}

func freePort(t *testing.T) int {
	t.Helper()
	for {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		p := l.Addr().(*net.TCPAddr).Port
		l.Close()
		if p != 7477 {
			return p
		}
	}
}

func waitListen(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second); err == nil {
			c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("nothing listens on %d", port)
}

func getJSON(t *testing.T, u, token string, v any) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("GET %s: %d %s", u, res.StatusCode, b)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("GET %s: %v in %s", u, err, b)
	}
}

// liveTicket mints a one-use live ticket from the daemon at base (ADR 0022).
func liveTicket(t *testing.T, base, token string) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "POST", base+"/v1/live/ticket", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b struct {
		Ticket string `json:"ticket"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&b) != nil {
		t.Fatalf("live ticket: %d", res.StatusCode)
	}
	return b.Ticket
}

// liveUntil reads live frames until one carries want.
func liveUntil(t *testing.T, c *wsframe.Conn, want string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		b, err := c.Read(deadline)
		if err != nil {
			t.Fatalf("live: no frame with %s: %v", want, err)
		}
		if bytes.Contains(b, []byte(want)) {
			return
		}
	}
}
