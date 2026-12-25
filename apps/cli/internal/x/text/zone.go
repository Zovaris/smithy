package text

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// localtime is the link by which the system names its zone.
var localtime = "/etc/localtime"

// ZoneName is this machine's time zone by its full name (America/Bogota) where the system says it,
// else t's short one.
func ZoneName(t time.Time) string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	if p, err := filepath.EvalSymlinks(localtime); err == nil {
		if _, name, ok := strings.Cut(p, "zoneinfo/"); ok {
			return name
		}
	}
	name, _ := t.Zone()
	return name
}
