package auth

import (
	"os"
	"slices"
	"testing"
)

// A named bot's key is read from the file alone, and a broken file says why.
func TestNamesAndFromFile(t *testing.T) {
	home(t)
	t.Setenv("DISCORD_API_KEY", "fromenv")
	if n, err := Names(); err != nil || len(n) != 0 {
		t.Fatalf("no file: %q %v", n, err)
	}
	for _, svc := range []string{"telegram:beta", "discord"} {
		if err := Set(svc, "key-of-"+svc); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := Names(); err != nil || !slices.Equal(n, []string{"discord", "telegram:beta"}) {
		t.Errorf("Names = %q %v", n, err)
	}
	if k, err := FromFile("discord"); err != nil || k != "key-of-discord" {
		t.Errorf("FromFile = %q %v", k, err)
	}
	if k, err := FromFile("slack"); err != nil || k != "" {
		t.Errorf("unset key = %q %v", k, err)
	}
	if _, err := FromFile("../x"); err == nil {
		t.Error("a bad service name was read")
	}
	if err := os.WriteFile(File(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Names(); err == nil {
		t.Error("Names hid a broken file")
	}
	if _, err := FromFile("discord"); err == nil {
		t.Error("FromFile hid a broken file")
	}
	if k := Stored("discord"); k != "" {
		t.Errorf("Stored = %q", k)
	}
}
