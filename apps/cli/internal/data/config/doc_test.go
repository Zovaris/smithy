package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Several keys change in one write, other numbers keep their digits, and a refused change writes nothing.
func TestUpdateChangesSeveralKeysOrNone(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	if err := os.WriteFile(f, []byte(`{"other":{"id":123456789012345678},"connect":{"discord":{"chat":"1","notify":"2"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Update(func(d Doc) error {
		if d.Get("connect.discord.chat") != "1" || d.Get("connect.slack.chat") != "" {
			t.Errorf("read %q, %q", d.Get("connect.discord.chat"), d.Get("connect.slack.chat"))
		}
		d.Set("connect.channels", []string{"a"})
		d.Unset("connect.discord.chat")
		d.Unset("connect.slack.chat")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := User()
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"connect.channels": `["a"]`, "connect.discord.chat": "", "connect.discord.notify": "2", "other.id": "123456789012345678"} {
		if got := d.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	before, _ := os.ReadFile(f)
	stop := errors.New("stop")
	if err := Update(func(d Doc) error { d.Set("connect.channels", nil); return stop }); !errors.Is(err, stop) {
		t.Errorf("err = %v", err)
	}
	if after, _ := os.ReadFile(f); string(after) != string(before) {
		t.Errorf("a refused change was written: %s", after)
	}
	if err := os.WriteFile(f, []byte(`{"a":1} trailing`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Update(func(Doc) error { return nil }); err == nil || !strings.Contains(err.Error(), f) {
		t.Errorf("a broken file: %v", err)
	}
}
