package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

var errPersonal = errors.New("that is about a person: they change it by saying so (the tool person) or in Settings, under You")

// ConfigTools read and change smithy settings with the settings API's rules: config.Apply's
// validation, no secrets (masked on read, refused on write) and no config.OwnerOnly key, which only
// this machine's daemon token changes. worker (an autonomous or launched worker) gets no writes.
func ConfigTools(worker bool) []Tool {
	show := func(key string) string {
		v, src, err := config.Effective(key)
		if err != nil {
			v, src = "", "unset"
		}
		if config.Secret(key) && v != "" {
			v = "****"
		}
		return key + " = " + text.Clean(v) + " (" + src + ")"
	}
	return []Tool{
		{Name: "config_get", Description: "Read smithy settings (the effective value and where it comes from: repo, user or default). With no key, every known setting. Secrets are masked.",
			Schema: Object(map[string]any{"key": Str("a setting such as warden.max; empty for all")}),
			Call: func(_ context.Context, a Args) (string, error) {
				key, err := a.Line("key", 200, false)
				if err != nil {
					return "", err
				}
				if key != "" {
					if err := config.ValidKey(key); err != nil {
						return "", err
					}
					if config.Personal(key) {
						return "", errPersonal
					}
					return show(key), nil
				}
				var b strings.Builder
				for _, k := range config.Known {
					if !config.Personal(k.Key) {
						b.WriteString(show(k.Key) + "\n")
					}
				}
				return b.String(), nil
			}},
		{Name: "config_set", Description: "Change one smithy setting in the user's settings, validated like smithy config set. Secrets and settings that decide access or what agents may do (daemon.*, guard.*, kit.*, remote.*, roster, session.max, auto.max_per_day, auto.merge, notification targets, …) are refused: the user changes those.",
			Schema: Object(map[string]any{"key": Str("the setting"), "value": Str("the new value"), "unset": Bool("remove the setting instead (back to its default)")}, "key"),
			Call: func(_ context.Context, a Args) (string, error) {
				if worker {
					return "", errors.New("config_set is off for autonomous and launched workers: report the setting you need instead")
				}
				key, err := a.Line("key", 200, true)
				if err != nil {
					return "", err
				}
				value, err := a.String("value", 4<<10, false)
				if err != nil {
					return "", err
				}
				unset, err := a.Bool("unset")
				if err != nil {
					return "", err
				}
				if config.Personal(key) {
					return "", errPersonal
				}
				if config.Secret(key) {
					return "", fmt.Errorf("%s is a secret: the user stores it with smithy auth", key)
				}
				if config.OwnerOnly(key) {
					return "", config.OwnerOnlyError(key)
				}
				if unset {
					_, found, err := config.Remove(false, key)
					if err != nil {
						return "", err
					}
					if !found {
						return key + " was not set", nil
					}
					return "unset " + key, nil
				}
				_, saved, note, err := config.Apply(false, key, value)
				if err != nil {
					return "", err
				}
				out := key + " = " + text.Clean(saved)
				if note != "" {
					out += "\n" + text.Clean(note)
				}
				return out, nil
			}},
	}
}
