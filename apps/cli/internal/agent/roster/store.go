package roster

import (
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func init() { config.CheckRoster = Validate }

// ConfigSource reads settings for the roster: repo, then user, then default (roster itself is user-only).
func ConfigSource(key string) (string, bool) {
	v, _, err := config.Effective(key)
	return v, err == nil && v != ""
}

var migrateFn = Migrate

// Current is the user's roster. The first load with none saved migrates models.* and roles.*
// into one and saves it; notes say so, and name old keys that are deprecated from then on.
func Current() (Roster, []string, error) {
	r, err := Load(ConfigSource)
	if err != nil {
		return r, nil, err
	}
	var notes []string
	if !r.Present {
		m, ok, err := migrateFn(userSource)
		if err != nil {
			return r, []string{"roster migration failed, nothing migrated: " + err.Error() + " (smithy onboard or smithy roster model add)"}, nil
		}
		if !ok {
			return r, nil, nil
		}
		if err := Save(m); err != nil {
			return r, nil, err
		}
		r = m
		notes = append(notes, "migrated models.* and roles.* into roster (once; smithy roster shows it)")
	}
	if d := Deprecated(ConfigSource); len(d) > 0 {
		notes = append(notes, "deprecated: "+strings.Join(d, ", ")+" (the roster replaces them; smithy config unset <key>)")
	}
	return r, notes, nil
}

// Save validates r and writes it to the user's config.json.
func Save(r Roster) error {
	b, err := r.JSON()
	if err != nil {
		return err
	}
	if err := Validate(string(b)); err != nil {
		return err
	}
	return config.Set(config.UserFile(), Key, string(b))
}

// userSource reads the user's own settings only: a migration writes the user's roster, so a
// cloned repo's models.* or roles.* must never reach it.
func userSource(key string) (string, bool) {
	v, err := config.UserGet(key, "")
	return v, err == nil && v != ""
}
