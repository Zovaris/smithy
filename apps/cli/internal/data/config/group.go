package config

import "strings"

// Groups are the sections settings show under, in order; the TUI's /config tabs and the web's
// Settings both read a row's group from the daemon, so the names stay the same in both.
var Groups = []string{"You", "Appearance", "Agent", "Models", "Safety", "Workflow", "Tend", "Serve", "Notify", "Access", "Advanced"}

// groupPrefixes map a key prefix to its group; the longest matching prefix wins.
var groupPrefixes = map[string]string{
	"you.":                "You",
	"people":              "You",
	"ui.":                 "Appearance",
	"session.":            "Agent",
	"sessions.":           "Agent",
	"agent.":              "Agent",
	"ask.":                "Agent",
	"shell.":              "Agent",
	"kit.":                "Agent",
	"context.":            "Agent",
	"agent.permissions":   "Safety",
	"files.":              "Safety",
	"guard.":              "Safety",
	"auto.sandbox":        "Safety",
	"session.model":       "Models",
	"btw.":                "Models",
	"roles.":              "Models",
	"decide.":             "Models",
	"pool.":               "Models",
	"provider.":           "Models",
	"warden.worker_model": "Models",
	"tasks.":              "Workflow",
	"git.":                "Workflow",
	"warden.":             "Workflow",
	"route.":              "Workflow",
	"stack.":              "Workflow",
	"ci.":                 "Workflow",
	"board.":              "Workflow",
	"linear.":             "Workflow",
	"tend.":               "Tend",
	"watch.":              "Tend",
	"auto.":               "Serve",
	"schedule.":           "Serve",
	"notify.":             "Notify",
	"connect.":            "Notify",
	"daemon.":             "Advanced",
	"daemon.allow":        "Access",
	"daemon.listen":       "Access",
	"daemon.origins":      "Access",
	"daemon.trusted_":     "Access",
	"remote.":             "Access",
	"webhooks.":           "Advanced",
}

// GroupOf is the section key shows under; Advanced holds what no prefix claims.
func GroupOf(key string) string {
	best, g := 0, "Advanced"
	for p, grp := range groupPrefixes {
		if strings.HasPrefix(key, p) && len(p) > best {
			best, g = len(p), grp
		}
	}
	return g
}
