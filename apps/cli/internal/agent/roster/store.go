package roster

import (
	"cmp"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func init() { config.CheckRoster = Validate }

// ConfigSource reads settings for the roster: repo, then user, then default (roster itself is user-only).
func ConfigSource(key string) (string, bool) {
	v, _, err := config.Effective(key)
	return v, err == nil && v != ""
}

// Current is the user's roster; with none saved, the built-in roles and no models.
func Current() (Roster, error) { return Load(ConfigSource) }

// CheapModel is the first cheap roster model of harness through provider ("" is the harness's own
// vendor, any for a harness with none); false when none.
func (r Roster) CheapModel(harness, provider string) (Entry, bool) {
	provider = cmp.Or(provider, vendor[harness])
	for _, e := range r.Models {
		if e.Tier == Cheap && e.Harness == harness && (provider == "" || e.Provider == provider) {
			return e, true
		}
	}
	return Entry{}, false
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
