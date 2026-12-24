package connect

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// maker is a Bot that can make a channel in the server, workspace or group of the channel near, and let
// who in. An id with an error is a channel that was made and that who could not be let into.
type maker interface {
	NewChannel(ctx context.Context, near, name, about, who string) (id string, err error)
}

// NewChannel makes a channel named name beside the running channel whose key is near, on the same bot.
func (h *Hub) NewChannel(ctx context.Context, near, name, about, who string) (string, error) {
	h.mu.Lock()
	i := slices.IndexFunc(h.Conns, func(c Connector) bool { return c.Name() == near })
	var r *Room
	if i >= 0 {
		r, _ = h.Conns[i].(*Room)
	}
	h.mu.Unlock()
	if r == nil {
		return "", errors.New("there is no chat channel " + near)
	}
	m, ok := r.Bot.(maker)
	if !ok {
		return "", errors.New(cmp.Or(AppName(r.App), r.App) + " takes no new channels from smithy")
	}
	return m.NewChannel(ctx, r.ID, name, about, who)
}

// ChannelName is name as app takes it for a channel: Slack and Discord have no spaces or capitals there.
func ChannelName(app, name string) string {
	name = text.Cut(text.Clean(name), MaxName)
	if app == "telegram" {
		return name
	}
	return strings.Trim(strings.Map(func(c rune) rune {
		if c = unicode.ToLower(c); unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' {
			return c
		}
		return '-'
	}, name), "-")
}

// NewChannel makes a text channel in the server of near and in its category, whose permissions it takes.
func (d *Discord) NewChannel(ctx context.Context, near, name, about, _ string) (string, error) {
	var at struct {
		Guild  string `json:"guild_id"`
		Parent string `json:"parent_id"`
	}
	if err := d.call(ctx, "GET", "/channels/"+near, nil, &at); err != nil {
		return "", err
	}
	if !snowflakeRe.MatchString(at.Guild) {
		return "", errors.New("discord: that channel is on no server")
	}
	body := map[string]any{"name": name, "type": 0, "topic": about}
	if at.Parent != "" {
		body["parent_id"] = at.Parent
	}
	var r struct {
		ID string `json:"id"`
	}
	err := d.call(ctx, "POST", "/guilds/"+at.Guild+"/channels", body, &r)
	switch {
	case isRejected(err) && strings.Contains(err.Error(), "HTTP 403"):
		return "", fmt.Errorf("on Discord the bot needs the permission Manage Channels, on the server or in that category (%w)", err)
	case err != nil:
		return "", err
	case !snowflakeRe.MatchString(r.ID):
		return "", errors.New("discord: channel without an id")
	}
	return r.ID, nil
}

// NewChannel makes a public channel and invites who.
func (s *Slack) NewChannel(ctx context.Context, _, name, _, who string) (string, error) {
	scope := func(err error) error {
		if err != nil && strings.HasSuffix(err.Error(), " missing_scope") {
			return fmt.Errorf("the Slack app needs the bot scope channels:manage, and to be installed again once it has it (%w)", err)
		}
		return err
	}
	var r struct {
		Channel struct {
			ID string `json:"id"`
		} `json:"channel"`
	}
	if err := s.call(ctx, "conversations.create", s.Token, map[string]any{"name": name}, &r); err != nil {
		return "", scope(err)
	}
	if !slackChRe.MatchString(r.Channel.ID) {
		return "", errors.New("slack: channel without an id")
	}
	if who == "" {
		return r.Channel.ID, nil
	}
	return r.Channel.ID, scope(s.call(ctx, "conversations.invite", s.Token, map[string]any{"channel": r.Channel.ID, "users": who}, nil))
}

// NewChannel makes a topic in the group of near, which everyone in the group sees.
func (t *Telegram) NewChannel(ctx context.Context, near, name, _, _ string) (string, error) {
	group, _ := spot(near, "")
	id, err := t.topic(ctx, group, name)
	if isRejected(err) {
		return "", fmt.Errorf("the Telegram group needs Topics on, and the bot as an admin with the right Manage Topics (%w)", err)
	}
	return group + "/" + id, err
}
