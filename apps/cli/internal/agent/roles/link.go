package roles

import (
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func init() { config.Linked = LinkMain }

// LinkMain keeps the one new-session default in the user's settings after key changed there:
// a roles.main write moves session.agent/session.model to its primary, a session.agent write
// takes that agent's remembered model (else its own default), and a session.agent or
// session.model write moves the primary to them, fallbacks kept. It reports the roles.main it
// rewrote ("" when nothing moved) and the primary that was there.
func LinkMain(key string) (now, was string, err error) {
	switch key {
	case Key("main"):
		c, i := userMain()
		if i < 0 {
			return "", "", nil
		}
		f := config.UserFile()
		if err := Remember(c[i].Agent, c[i].Model); err != nil {
			return "", "", err
		}
		if err := config.Set(f, "session.agent", c[i].Agent); err != nil {
			return "", "", err
		}
		if c[i].Model == "" {
			_, err = config.Unset(f, "session.model")
			return "", "", err
		}
		return "", "", config.Set(f, "session.model", c[i].Model)
	case "session.agent":
		a, _ := config.UserGet("session.agent", "")
		f := config.UserFile()
		if m := Remembered(a); m != "" {
			if err := config.Set(f, "session.model", m); err != nil {
				return "", "", err
			}
		} else if _, err := config.Unset(f, "session.model"); err != nil {
			return "", "", err
		}
		return SessionToMain()
	case "session.model":
		return SessionToMain()
	}
	return "", "", nil
}

// SessionToMain makes roles.main's primary session.agent:session.model when they differ (roles.main
// itself when unset) and remembers the model for that agent: the picker's save, and the daemon's
// start-up repair of a config whose two disagree.
func SessionToMain() (now, was string, err error) {
	a, _ := config.UserGet("session.agent", "")
	m, _ := config.UserGet("session.model", "")
	if a == "" {
		return "", "", nil
	}
	if strings.HasPrefix(a, "api:") {
		m = ""
	}
	if err := Remember(a, m); err != nil {
		return "", "", err
	}
	pick := Entry{Agent: a, Model: m}
	c, i := userMain()
	switch {
	case i < 0:
		c = append([]Entry{pick}, c...)
	case c[i] == pick:
		return "", "", nil
	default:
		was = c[i].String()
		c[i] = pick
	}
	now = Format(c)
	return now, was, config.Set(config.UserFile(), Key("main"), now)
}

// userMain is the user's roles.main and the index of its primary, the first entry that is not
// session; -1 when it has none.
func userMain() ([]Entry, int) {
	v, _ := config.UserGet(Key("main"), "")
	c, err := ParseChain(v)
	if err != nil {
		return nil, -1
	}
	return c, slices.IndexFunc(c, func(e Entry) bool { return e.Agent != Session })
}

// rememberKey is the setting that holds the model last picked for agent.
func rememberKey(agent string) string { return "session.models." + agent }

// Remember keeps model as agent's last pick, so switching back to agent brings it back; an API
// agent (its model is in its name) or no model keeps nothing.
func Remember(agent, model string) error {
	if model == "" || !agentRe.MatchString(agent) {
		return nil
	}
	if v, _ := config.UserGet(rememberKey(agent), ""); v == model {
		return nil
	}
	return config.Set(config.UserFile(), rememberKey(agent), model)
}

// Remembered is the model last picked for agent, "" when none.
func Remembered(agent string) string {
	if !agentRe.MatchString(agent) {
		return ""
	}
	v, _ := config.UserGet(rememberKey(agent), "")
	return v
}
