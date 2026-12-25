package config

import (
	"encoding/json"
	"errors"
	"fmt"

	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// What smithy knows of the people it talks with (package person): you.* is who owns this smithy, PeopleKey
// everybody else it met in a chat channel, a JSON object by account ("discord:123").
const (
	YouPrefix = "you."
	PeopleKey = "people"
)

// Talks are the ways of talking you.talk picks from.
var Talks = []string{"short", "warm", "why", "challenge"}

var youMax = map[string]int{"name": 60, "language": 40, "words": 300, "work": 300}

var accountRe = lazyre.Lazy(`^(discord|slack|telegram):[A-Za-z0-9_-]{1,64}$`)

// Personal reports a key that says who somebody is. A repo never sets one, and no agent reads or writes it
// as a setting: the tool person does that, for the person who asks.
func Personal(key string) bool {
	return key == "you" || strings.HasPrefix(key, YouPrefix) || key == PeopleKey || strings.HasPrefix(key, PeopleKey+".")
}

// Plain is what a person wrote as it can stand in the note an agent is told: one line, without the marks of a tag.
func Plain(s string) string {
	return text.Clean(strings.NewReplacer("<", " ", ">", " ").Replace(s))
}

// normalizePersonal gives a Personal key's value as saved: one line, with no markup that could pass for the
// frame it is told in, and short, since it goes along with the messages.
func normalizePersonal(key, value string) (string, error) {
	field, _ := strings.CutPrefix(key, YouPrefix)
	switch {
	case key == PeopleKey:
		var all map[string]map[string]any
		if json.Unmarshal([]byte(value), &all) != nil {
			return "", errors.New("people must be a JSON object of accounts")
		}
		return strings.TrimSpace(value), nil
	case field == "asked":
		return typed(key, value)
	case field == "talk":
		if strings.TrimSpace(value) == "" {
			return "", nil
		}
		return typed(key, value)
	case field == "accounts":
		l := CommaList(value)
		if i := slices.IndexFunc(l, func(a string) bool { return !accountRe.MatchString(a) }); i >= 0 {
			return "", fmt.Errorf("%s: %q is not <app>:<user id>, such as discord:123", key, l[i])
		}
		return strings.Join(l, ","), nil
	case youMax[field] == 0:
		return "", fmt.Errorf("there is no setting %s", key)
	}
	v := Plain(value)
	if n := utf8.RuneCountInString(v); n > youMax[field] {
		return "", fmt.Errorf("%s takes up to %d characters, not %d", key, youMax[field], n)
	}
	return v, nil
}
