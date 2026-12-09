package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// serversScene is /servers over connectScene with fake operations that record what ran.
func serversScene(t *testing.T) (chatView, *[]string) {
	t.Helper()
	m := connectScene(t)
	var ran []string
	devs := []api.Device{{ID: "d1", Name: "phone", Scope: "ro", LastSeen: time.Now().Add(-2 * time.Minute), LastAddr: "100.64.0.9"}}
	m.serverOps = serversOps{
		rename:  func(o, n string) error { ran = append(ran, "rename "+o+" "+n); return nil },
		use:     func(n string) error { ran = append(ran, "use "+n); return nil },
		remove:  func(n string) error { ran = append(ran, "remove "+n); return nil },
		devices: func() ([]api.Device, error) { return devs, nil },
		revoke:  func(id string) error { ran = append(ran, "revoke "+id); return nil },
		pair: func(scope string) (api.PairCode, error) {
			ran = append(ran, "pair "+scope)
			return api.PairCode{Code: "ABCD-2345", Expires: time.Now().Add(5 * time.Minute), Scope: scope, Join: "smithy://pair/ABCD-2345/id/box/https://box.tail1.ts.net"}, nil
		},
	}
	return runCmd(m, m.showServers()), &ran
}

func TestServersOpensADetailWithTheVerbs(t *testing.T) {
	t.Parallel()
	m, ran := serversScene(t)
	m, c := pick(t, m, "home")
	m = runCmd(m, c)
	if m.switchTo != nil || m.picker == nil || m.picker.detail != "home" {
		t.Fatalf("enter on a server in /servers opens its actions, not a switch: %+v", m.picker)
	}
	out := screen(m)
	for _, want := range []string{"Connect", "Make default", "Rename", "Remove", "Back"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	m, c = pick(t, m, "Make default")
	m = runCmd(m, c)
	if strings.Join(*ran, ",") != "use home" || m.picker == nil || !strings.Contains(screen(m), "home is the default") {
		t.Fatalf("make default: %v\n%s", *ran, screen(m))
	}
}

func TestServersRenameAndRemoveAsk(t *testing.T) {
	t.Parallel()
	m, ran := serversScene(t)
	m, _ = pick(t, m, "home")
	m, _ = pick(t, m, "Rename")
	m = typeInBox(m, "studio")
	m, c := pick(t, m, "Rename home to studio")
	m = runCmd(m, c)
	m, _ = pick(t, m, "cloud")
	m, _ = pick(t, m, "Remove")
	if len(*ran) != 1 || !strings.Contains(screen(m), "enter again") {
		t.Fatalf("remove asks once more: %v\n%s", *ran, screen(m))
	}
	m, c = pick(t, m, "Remove cloud")
	if m = runCmd(m, c); m.picker == nil || !strings.Contains(screen(m), "removed cloud") {
		t.Fatalf("the box stays with what it did:\n%s", screen(m))
	}
	if strings.Join(*ran, ",") != "rename home studio,remove cloud" {
		t.Fatalf("%v", *ran)
	}
}

func TestServersDevicesListRevokeAndPair(t *testing.T) {
	t.Parallel()
	m, ran := serversScene(t)
	m, _ = pick(t, m, "local")
	m, c := pick(t, m, "Devices")
	m = runCmd(m, c)
	out := screen(m)
	for _, want := range []string{"phone", "read only", "2m ago", "Pair a device"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	m, _ = pick(t, m, "phone")
	m, c = pick(t, m, "Revoke phone")
	m = runCmd(m, c)
	m, c = pick(t, m, "Pair a device, full access")
	m = runCmd(m, c)
	if strings.Join(*ran, ",") != "revoke d1,pair rw" || !strings.Contains(screen(m), "smithy join smithy://pair/ABCD-2345") {
		t.Fatalf("%v\n%s", *ran, screen(m))
	}
}

func TestServersOnlyLocalHasDevices(t *testing.T) {
	t.Parallel()
	m, _ := serversScene(t)
	m, _ = pick(t, m, "home")
	for _, it := range m.palItems() {
		if strings.Contains(it.label, "Devices") {
			t.Fatal("a saved server's devices are managed on that machine")
		}
	}
}
