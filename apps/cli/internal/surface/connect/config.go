package connect

import (
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
)

var (
	botTokenRe  = lazyre.Lazy(`^[0-9]+:[A-Za-z0-9_-]+$`)
	chatIDRe    = lazyre.Lazy(`^-?[0-9]+(/[0-9]+)?$`)
	slackBotRe  = lazyre.Lazy(`^xoxb-[A-Za-z0-9-]+$`)
	slackAppRe  = lazyre.Lazy(`^xapp-[A-Za-z0-9-]+$`)
	discordRe   = lazyre.Lazy(`^[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{20,}$`)
	slackChRe   = lazyre.Lazy(`^[CG][A-Z0-9]{6,}$`)
	slackUserRe = lazyre.Lazy(`^[UW][A-Z0-9]{2,}$`)
)

// Kinds is the set of kinds connector name sends: connect.<name>.kinds, else a notify.kinds the
// user set, else DefaultKinds.
func Kinds(name string) map[string]bool {
	if v := config.Get("connect."+name+".kinds", ""); strings.TrimSpace(v) != "" {
		return kindSet(v)
	}
	return defaultKinds()
}

// defaultKinds is a notify.kinds the user set, else DefaultKinds.
func defaultKinds() map[string]bool {
	if v, src, err := config.Effective("notify.kinds"); err == nil && src != "default" {
		return kindSet(v)
	}
	return kindSet(strings.Join(DefaultKinds(), ","))
}

func kindSet(v string) map[string]bool {
	on := map[string]bool{}
	for _, k := range strings.Split(v, ",") {
		if k = strings.TrimSpace(k); k != "" {
			on[k] = true
		}
	}
	return on
}

// File is the hub's state file.
func File() string { return filepath.Join(layout.Home(), "connect.json") }

// DefaultKinds are notify.Kinds plus the kinds only the daemon sends; the weekly report is
// opt-in (add report to connect.<name>.kinds).
func DefaultKinds() []string {
	return append(append([]string{}, notify.Kinds...), "pr_merged", "ci_red")
}
