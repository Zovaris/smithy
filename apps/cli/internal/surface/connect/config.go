package connect

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
)

var (
	botTokenRe = lazyre.Lazy(`^[0-9]+:[A-Za-z0-9_-]+$`)
	chatIDRe   = lazyre.Lazy(`^-?[0-9]+$`)
	slackBotRe = lazyre.Lazy(`^xoxb-[A-Za-z0-9-]+$`)
	slackAppRe = lazyre.Lazy(`^xapp-[A-Za-z0-9-]+$`)
	discordRe  = lazyre.Lazy(`^[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{20,}$`)
	slackChRe  = lazyre.Lazy(`^[CG][A-Z0-9]{6,}$`)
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

// token is app's bot token (and Slack's app-level one), from smithy auth only, never from config.
// used says whether a channel needs it: with none, a missing token is fine.
func token(app string, used bool) (tok, socket string, err error) {
	if app == "slack" && !used {
		return "", "", nil
	}
	tok, _, err = auth.Get(app)
	if err != nil {
		return "", "", err
	}
	if tok == "" {
		if used {
			err = errors.New(app + ": no bot token (smithy auth set " + app + ")")
		}
		return "", "", err
	}
	switch app {
	case "telegram":
		if !botTokenRe.MatchString(tok) {
			err = errors.New("telegram: the stored token is not a bot token")
		}
	case "discord":
		if tok = strings.TrimPrefix(tok, "Bot "); !discordRe.MatchString(tok) {
			err = errors.New("discord: the stored token is not a bot token")
		}
	case "slack":
		if !slackBotRe.MatchString(tok) {
			return "", "", errors.New("slack: the stored slack token is not a bot token (xoxb-)")
		}
		if socket, _, err = auth.Get("slack_app"); err != nil {
			return "", "", err
		}
		if socket == "" {
			err = errors.New("slack: no app-level token for Socket Mode (smithy auth set slack_app)")
		} else if !slackAppRe.MatchString(socket) {
			err = errors.New("slack: the stored slack_app token is not an app-level token (xapp-)")
		}
	}
	if err == nil && !used {
		err = errors.New(app + ": a token is stored but no channel is set (connect.channels, or connect." + app + ".notify)")
	}
	return tok, socket, err
}

// FromConfig builds a Room for every channel that can run, one Bot per app; the error says why the
// others are off.
func FromConfig() ([]Connector, error) {
	sts, err := List()
	errs := []error{err}
	var cs []Connector
	for _, app := range Apps {
		var chs []Channel
		seen := map[string]bool{}
		for _, s := range sts {
			switch {
			case s.App != app:
			case s.Err == "":
				chs = append(chs, s.Channel)
			case !seen[s.Err]:
				seen[s.Err] = true
				errs = append(errs, errors.New(app+": "+s.Name+": "+s.Err))
			}
		}
		if len(chs) == 0 {
			continue
		}
		tok, socket, err := token(app, true)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var b Bot
		switch app {
		case "telegram":
			b = &Telegram{Token: tok, Channels: chs, OffsetFile: filepath.Join(layout.Home(), "telegram.offset")}
		case "slack":
			b = &Slack{Token: tok, AppToken: socket, Channels: chs}
		case "discord":
			b = &Discord{Token: tok, Channels: chs}
		}
		for _, c := range chs {
			cs = append(cs, &Room{Channel: c, Bot: b})
		}
	}
	for _, s := range sts {
		if !slices.Contains(Apps, s.App) {
			errs = append(errs, errors.New(s.Name+": "+s.Err))
		}
	}
	return cs, errors.Join(errs...)
}

// File is the hub's state file.
func File() string { return filepath.Join(layout.Home(), "connect.json") }

// DefaultKinds are notify.Kinds plus the kinds only the daemon sends; the weekly report is
// opt-in (add report to connect.<name>.kinds).
func DefaultKinds() []string {
	return append(append([]string{}, notify.Kinds...), "pr_merged", "ci_red")
}
