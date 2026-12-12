package agents

import (
	"os/exec"
	"strings"
)

// InstallCommand is the one shell command that installs agent CLI name, when the catalog holds
// one smithy can run. Some entries only name a page to read; those are not runnable.
func InstallCommand(name string) (string, bool) {
	for _, a := range KnownCLIs {
		if a.Name == name {
			c := strings.TrimSpace(a.Install)
			return c, c != "" && !strings.HasPrefix(c, "see ")
		}
	}
	return "", false
}

// Installed says whether agent CLI name is on this process's PATH.
func Installed(name string) bool {
	_, err := exec.LookPath(Bin(name))
	return err == nil
}
