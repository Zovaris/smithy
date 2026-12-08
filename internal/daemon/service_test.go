package daemon

import (
	"bytes"
	"strings"
	"testing"
)

func testService(goos string, system bool) service {
	return service{goos: goos, home: "/home/u", exe: "/opt/smithy bin/smithy", path: "/usr/bin:/opt/agents",
		log: "/home/u/.smithy/daemon.log", user: "u", uid: 501, port: 7480, system: system, smithyHome: "/data/smithy"}
}

func TestServiceUnits(t *testing.T) {
	t.Parallel()
	mac := testService("darwin", false)
	if mac.file() != "/home/u/Library/LaunchAgents/dev.smithy.daemon.plist" {
		t.Fatalf("plist at %s", mac.file())
	}
	for _, want := range []string{"<string>/opt/smithy bin/smithy</string>", "<string>persistent</string>", "<string>7480</string>",
		"<key>PATH</key><string>/usr/bin:/opt/agents</string>", "<key>AbandonProcessGroup</key><true/>", "<key>SMITHY_SERVICE</key>", "daemon.log", "<key>SMITHY_HOME</key><string>/data/smithy</string>"} {
		if !strings.Contains(mac.unit(), want) {
			t.Errorf("plist lacks %q:\n%s", want, mac.unit())
		}
	}
	user := testService("linux", false)
	if user.file() != "/home/u/.config/systemd/user/smithy.service" {
		t.Fatalf("user unit at %s", user.file())
	}
	for _, want := range []string{`ExecStart="/opt/smithy bin/smithy" daemon --mode persistent --port 7480`, "KillMode=process",
		"Environment=PATH=/usr/bin:/opt/agents", "Environment=SMITHY_HOME=/data/smithy", "Restart=on-failure", "StandardOutput=append:/home/u/.smithy/daemon.log", "WantedBy=default.target"} {
		if !strings.Contains(user.unit(), want) {
			t.Errorf("user unit lacks %q:\n%s", want, user.unit())
		}
	}
	if strings.Contains(user.unit(), "User=") {
		t.Error("a user unit names a User")
	}
	sys := testService("linux", true)
	if sys.file() != "/etc/systemd/system/smithy.service" || !strings.Contains(sys.unit(), "User=u\n") || !strings.Contains(sys.unit(), "multi-user.target") {
		t.Errorf("system unit %s:\n%s", sys.file(), sys.unit())
	}
	if got := strings.Join(sys.loadCmds()[0], " "); got != "systemctl daemon-reload" {
		t.Errorf("system unit uses %q", got)
	}
	if got := strings.Join(user.loadCmds()[0], " "); got != "systemctl --user daemon-reload" {
		t.Errorf("user unit uses %q", got)
	}
	win := testService("windows", false)
	create := strings.Join(win.loadCmds()[0], " ")
	for _, want := range []string{"/SC ONLOGON", "/TN smithy-daemon", `"/opt/smithy bin/smithy" daemon --mode persistent --port 7480`} {
		if !strings.Contains(create, want) {
			t.Errorf("schtasks create %q lacks %q", create, want)
		}
	}
	if got := strings.Join(mac.restartCmds()[0], " "); got != "launchctl kickstart -k gui/501/dev.smithy.daemon" {
		t.Errorf("mac restart %q", got)
	}
}

func TestServiceInstallDryRunChangesNothing(t *testing.T) {
	t.Parallel()
	s := testService("linux", false)
	s.home = t.TempDir()
	var out, errb bytes.Buffer
	if code := s.install(&out, &errb, true); code != 0 {
		t.Fatalf("dry run: %d %s", code, errb.String())
	}
	if s.installed() {
		t.Fatal("a dry run wrote the unit")
	}
	for _, want := range []string{"would write " + s.file(), "KillMode=process", "would run: systemctl --user enable smithy.service"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestModeLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[[2]string]string{{"linger", "20s"}: "linger 20s", {"linger", "5m0s"}: "linger 5m", {"linger", "5m"}: "linger 5m", {"attached", ""}: "attached", {"", ""}: "unknown (an older daemon)"} {
		if got := modeLine(in[0], in[1]); got != want {
			t.Errorf("modeLine(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
