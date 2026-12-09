package daemon

import (
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// LocalKey is the setting that lets bare smithy and the desktop app start this machine's daemon.
const LocalKey = "client.local_daemon"

// LocalDaemonOn says whether a client may start this machine's daemon (client.local_daemon,
// default on; the installer's client role sets off).
func LocalDaemonOn() bool { return localOn(config.Get(LocalKey, "on")) }

func localOn(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off", "false", "0", "no":
		return false
	}
	return true
}
