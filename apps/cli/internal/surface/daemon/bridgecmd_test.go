package daemon

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
)

// TestHelperSSHHost plays the ssh host: it runs smithy bridge with the args ssh was given,
// against the test daemon at BRIDGE_ADDR.
func TestHelperSSHHost(t *testing.T) {
	addr := os.Getenv("BRIDGE_ADDR")
	if addr == "" {
		t.Skip("helper")
	}
	_, cmd, _ := strings.Cut(os.Getenv("BRIDGE_SEEN"), " -- box smithy bridge")
	fmt.Println("Last login: never")
	os.Exit(BridgeCmd(strings.Fields(cmd), BridgeEnv{
		Running: func() *Info { return &Info{Addr: addr} },
		Start:   func() (*Info, error) { return nil, fmt.Errorf("not running") },
		Token:   func() (string, error) { return testToken, nil },
		ID:      func() string { return "0123abcd" },
	}))
}

func TestJoinOverSSHBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	sv, local, _ := newRemoteTest(t)
	dir := t.TempDir()
	exe, _ := os.Executable()
	script := fmt.Sprintf("#!/bin/sh\nBRIDGE_SEEN=\"$*\" BRIDGE_ADDR=%q exec %q -test.run='^TestHelperSSHHost$'\n", strings.TrimPrefix(local.URL, "http://"), exe)
	ssh := filepath.Join(dir, "ssh")
	if err := os.WriteFile(ssh, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMITHY_SSH", ssh)

	file := filepath.Join(dir, "servers.json")
	var out, errb bytes.Buffer
	if code := remote.JoinCmd([]string{"ssh://me@box"}, remote.Env{File: file, Out: &out, Err: &errb, Host: func() string { return "laptop" }}); code != 0 {
		t.Fatalf("join: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "paired over ssh") {
		t.Fatalf("join said %q", out.String())
	}
	l, _ := remote.Load(file)
	if len(l.Servers) != 1 || l.Default != "box" || l.Servers[0].URL != "ssh://me@box" || !strings.HasPrefix(l.Servers[0].Token, "smd_") || l.Servers[0].ID != "0123abcd" {
		t.Fatalf("saved %+v", l)
	}
	s := l.Servers[0]
	if ds, _ := sv.Pair.Devices(); len(ds) != 1 || ds[0].Name != "laptop" {
		t.Fatalf("devices %+v", ds)
	}

	// Not the 2 s default: the stand-in ssh starts this whole test binary, slow on a busy runner.
	if st := remote.Probe(context.Background(), s, 15*time.Second); !st.Online || st.Err != "" {
		t.Fatalf("probe %+v", st)
	}
	if _, err := sv.Append("note", "", map[string]string{"n": "over ssh"}); err != nil {
		t.Fatal(err)
	}
	c := &Client{Base: s.URL, Token: s.Token}
	if _, err := c.State(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ch := make(chan ClientMsg, 16)
	go c.Follow(ctx, 0, ch)
	for {
		select {
		case m := <-ch:
			if m.Event != nil && strings.Contains(string(m.Event.Data), "over ssh") {
				return
			}
		case <-ctx.Done():
			t.Fatal("no event over the live channel through the bridge")
		}
	}
}

func TestBridgeWithoutTokenIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	_, local, _ := newRemoteTest(t)
	dir := t.TempDir()
	exe, _ := os.Executable()
	script := fmt.Sprintf("#!/bin/sh\nBRIDGE_SEEN=\"$*\" BRIDGE_ADDR=%q exec %q -test.run='^TestHelperSSHHost$'\n", strings.TrimPrefix(local.URL, "http://"), exe)
	ssh := filepath.Join(dir, "ssh")
	_ = os.WriteFile(ssh, []byte(script), 0o700)
	t.Setenv("SMITHY_SSH", ssh)
	if _, err := (&Client{Base: "ssh://box"}).State(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("no device token must be 401 through the bridge too: %v", err)
	}
}
