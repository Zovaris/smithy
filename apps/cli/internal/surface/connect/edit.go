package connect

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// ErrStale is a change made on settings that somebody else has changed since.
var ErrStale = errors.New("the channels were changed somewhere else meanwhile; check them and save again")

// Target is the channel a change is for: the entry At of connect.channels, or (At -1) the channel
// Key of an older setting; At -1 with no Key is a new one.
type Target struct {
	At  int
	Key string
}

// MaxName is the longest channel name, in characters.
const MaxName = 80

// rev names what the channels are read from: the list and the older settings.
func rev(d config.Doc) string {
	h := sha256.New()
	add := func(k string) { h.Write([]byte(k + "=" + d.Get(k) + "\n")) }
	add(config.ChannelsKey)
	for _, app := range Apps {
		add(oldKey[app])
		for _, f := range []string{"notify", "chat", "users", "kinds"} {
			add("connect." + app + "." + f)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// entries is the list as it is stored: entries smithy does not understand stay as they are.
func entries(d config.Doc) ([]json.RawMessage, error) {
	raw := d.Get(config.ChannelsKey)
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, errors.New(config.ChannelsKey + " is not a list of channels; fix it in " + config.UserFile() + " first")
	}
	return items, nil
}

// find is the channel t names in the settings of d, nil for a new one.
func find(d config.Doc, t Target) (*Status, error) {
	if t.At < 0 && t.Key == "" {
		return nil, nil
	}
	listed, err := parseChannels(d.Get(config.ChannelsKey))
	if err != nil {
		return nil, err
	}
	for _, app := range Apps {
		for _, s := range merge(old(d, app), listed, app) {
			if t.At < 0 && s.At < 0 && s.Key() == t.Key {
				return &s, nil
			}
		}
	}
	if t.At >= 0 && t.At < len(listed) {
		return &listed[t.At], nil
	}
	return nil, ErrStale
}

// Save writes c in the user's connect.channels, as a new entry or in t's place, when rev still names
// the settings. The other entries stay as they were written. A channel of an older setting becomes an entry:
// at the same place it goes before the old setting, which stays; moved elsewhere, the old setting
// goes, so it does not come back as a second channel. It returns the state keys before ("" for a
// new channel) and after.
func Save(rv string, t Target, c Channel) (from, to string, err error) {
	if err := checkEdit(&c); err != nil {
		return "", "", err
	}
	err = config.Update(func(d config.Doc) error {
		if rev(d) != rv {
			return ErrStale
		}
		was, err := find(d, t)
		if err != nil {
			return err
		}
		items, err := entries(d)
		if err != nil {
			return err
		}
		if was != nil && was.Locked {
			return errors.New(was.Name + " has something smithy does not know (" + was.Err + "); edit it in " + config.UserFile())
		}
		for _, o := range old(d, c.App) {
			if o.Key() == c.Key() && (was == nil || was.Key() != c.Key()) {
				return bad("channel", "%q (%s) is this channel already; edit that one", o.Name, o.From)
			}
		}
		b, err := json.Marshal(stored(c))
		if err != nil {
			return err
		}
		at := len(items)
		if was != nil && was.At >= 0 {
			at = was.At
			items[at] = b
		} else {
			items = append(items, b)
		}
		if was != nil {
			from = was.Key()
			if from != c.Key() {
				forget(d, *was)
			}
		}
		if err := fits(items, at); err != nil {
			return err
		}
		d.Set(config.ChannelsKey, items)
		return nil
	})
	return from, c.Key(), err
}

// Give makes the bot file as answer in the channel whose key is key.
func Give(key, as string) error {
	v := Read()
	i := slices.IndexFunc(v.Channels, func(s Status) bool { return s.Key() == key })
	if i < 0 {
		return errors.New("there is no chat channel " + key)
	}
	c := v.Channels[i]
	c.As = as
	_, _, err := Save(v.Rev, Target{At: c.At, Key: key}, c.Channel)
	return err
}

// fits says what is wrong with entry at in the list, or with one it breaks.
func fits(items []json.RawMessage, at int) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	_, errs, err := parseAll(string(raw))
	if err != nil {
		return err
	}
	if errs[at] != nil {
		return errs[at]
	}
	// A later entry with the same name or place is the one that parseAll blames.
	without := slices.Delete(slices.Clone(items), at, at+1)
	raw, _ = json.Marshal(without)
	_, before, err := parseAll(string(raw))
	if err != nil {
		return err
	}
	for i, e := range slices.Delete(errs, at, at+1) {
		if e != nil && before[i] == nil {
			return e
		}
	}
	return nil
}

// stored is c as an entry holds it: the default bot is left out.
func stored(c Channel) Channel {
	if c.Bot == DefaultBot {
		c.Bot = ""
	}
	return c
}

// checkEdit is check plus what only a channel being typed can be held to: an entry already in the
// file is not turned off for these.
func checkEdit(c *Channel) error {
	if err := c.check(); err != nil {
		return err
	}
	if utf8.RuneCountInString(c.Name) > MaxName {
		return bad("name", "name is over %d characters", MaxName)
	}
	want := map[string]string{
		"telegram": "user ids are numbers, not @names", "slack": "user ids look like U0123ABCD, not names", "discord": "user ids are long numbers, not names",
	}[c.App]
	for _, u := range c.Users {
		ok := snowflakeRe.MatchString(u)
		if c.App == "slack" {
			ok = slackUserRe.MatchString(u)
		}
		if !ok {
			return bad("users", "%q: %s", u, want)
		}
	}
	if c.Project != "" {
		if fi, err := os.Stat(c.Project); err != nil || !fi.IsDir() {
			return bad("project", "no such folder on the daemon's machine")
		}
	}
	return nil
}

// Remove takes the channel t names out of the user's settings, with the older setting that names
// the same place, when rev still names them. Its threads stay in the hub's state. It returns the
// channel's state key.
func Remove(rv string, t Target) (key string, err error) {
	err = config.Update(func(d config.Doc) error {
		if rev(d) != rv {
			return ErrStale
		}
		was, err := find(d, t)
		if err != nil {
			return err
		}
		if was == nil {
			return errors.New("no channel is named")
		}
		key = was.Key()
		forget(d, *was)
		if was.At < 0 {
			return nil
		}
		items, err := entries(d)
		if err != nil {
			return err
		}
		if items = slices.Delete(items, was.At, was.At+1); len(items) == 0 {
			d.Unset(config.ChannelsKey)
			return nil
		}
		d.Set(config.ChannelsKey, items)
		return nil
	})
	return key, err
}

// Older are the older settings that name s's place, those that go when it is removed.
func (s Status) Older() (keys []string) {
	d, err := config.User()
	if err != nil {
		return nil
	}
	for _, k := range oldPlaces(s) {
		if strings.TrimSpace(d.Get(k)) == s.ID {
			keys = append(keys, k)
		}
	}
	return keys
}

// oldPlaces are the older settings s may have been read from.
func oldPlaces(s Status) (keys []string) {
	if s.wasChat {
		keys = append(keys, "connect."+s.App+".chat")
	}
	if s.wasNotify {
		keys = append(keys, "connect."+s.App+".notify", oldKey[s.App])
	}
	return keys
}

// forget drops the older settings that name s's place, and no more: what they hid (a shadowed
// notify.telegram.chat, a chat channel that would now take the alerts) stays as it was.
func forget(d config.Doc, s Status) {
	get := func(k string) string { return strings.TrimSpace(d.Get(k)) }
	for _, k := range oldPlaces(s) {
		if get(k) == s.ID {
			d.Unset(k)
		}
	}
	if s.wasNotify && (get("connect."+s.App+".chat") != "" || get(oldKey[s.App]) != "") {
		d.Set("connect."+s.App+".notify", noNotify)
	}
}

// SaveBot stores a bot's token (and Slack's app-level one) in the key store. An empty one keeps what
// is stored; a new bot needs them all.
func SaveBot(app, bot, tok, socket string) error {
	if !slices.Contains(Apps, app) {
		return bad("app", "app must be one of %s", strings.Join(Apps, ", "))
	}
	if !botNameRe.MatchString(bot) {
		return bad("bot", "%s", botNameWant)
	}
	put := func(field, svc, val string, check func(string) (string, error)) (func() error, error) {
		if val = strings.TrimSpace(val); val == "" {
			if have, err := auth.FromFile(svc); err != nil || have != "" {
				return func() error { return nil }, err
			}
			return nil, bad(field, "the token is missing")
		}
		clean, err := check(val)
		if err != nil {
			return nil, bad(field, "%s", strings.Replace(err.Error(), "the stored", "this", 1))
		}
		return func() error { return auth.Set(svc, clean) }, nil
	}
	saves := []func() error{}
	f, err := put("token", BotKey(app, bot), tok, func(v string) (string, error) { return checkToken(app, v) })
	if err != nil {
		return err
	}
	saves = append(saves, f)
	if app == "slack" {
		f, err := put("socket", socketKey(bot), socket, func(v string) (string, error) {
			if !slackAppRe.MatchString(v) {
				return "", errors.New("this is not an app-level token (xapp-)")
			}
			return v, nil
		})
		if err != nil {
			return err
		}
		saves = append(saves, f)
	}
	if tok = strings.TrimPrefix(strings.TrimSpace(tok), "Bot "); tok != "" {
		for _, b := range Read().Bots {
			if b.App == app && b.Name != bot && b.tok == tok {
				return bad("token", "the bot %s has this token already", b.Name)
			}
		}
	}
	for _, f := range saves {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

// RemoveBot forgets a bot's tokens. A bot that a channel names stays: the channel goes, or moves to
// another bot, first.
func RemoveBot(app, bot string) (bool, error) {
	var used []string
	for _, s := range Read().Channels {
		if s.App == app && s.Bot == bot {
			used = append(used, s.Name)
		}
	}
	if len(used) > 0 {
		return false, errors.New("in use by " + strings.Join(used, ", ") + "; remove or move that first")
	}
	found, err := auth.Remove(BotKey(app, bot))
	if err == nil && app == "slack" {
		var also bool
		also, err = auth.Remove(socketKey(bot))
		found = found || also
	}
	return found, err
}
