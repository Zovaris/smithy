package connect

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// DiscordAPI and DiscordGateway are Discord's origins (vars for tests only, never settings, so a
// config edit can't send the token elsewhere).
var (
	DiscordAPI     = "https://discord.com/api/v10"
	DiscordGateway = "wss://gateway.discord.gg/?v=10&encoding=json"
)

// Gateway intents: GUILD_MESSAGES and MESSAGE_CONTENT (privileged: turn it on in the bot's
// settings, or thread replies arrive empty and are dropped).
const discordIntents = 1<<9 | 1<<15

var (
	snowflakeRe = lazyre.Lazy(`^[0-9]{1,20}$`)
	itokenRe    = lazyre.Lazy(`^[A-Za-z0-9_.-]{1,500}$`)
)

// Discord is one bot: public threads and button components in each of Channels, which may be on
// different servers (guilds), and one Gateway for what comes back. Only messages and presses from
// the guild of one of Channels and from a user a channel lists count.
type Discord struct {
	Token    string
	Channels []Channel
	// API and Gateway override DiscordAPI and DiscordGateway (tests only).
	API, Gateway string
	// Poll is how long Receive waits for events (default 25 s).
	Poll   time.Duration
	Client *http.Client
	// BufferWait is how long the Gateway reader waits on a full event buffer before it drops
	// the event and logs it (default 10 s).
	BufferWait time.Duration

	mu     sync.Mutex
	gw     *dgw
	guilds map[string]string // each channel's guild; a channel not in it yet is not heard
	lookup time.Time         // the last try to fill guilds
	deaf   map[string]string // why a channel cannot be read, already logged
	me     string            // the bot's user id, from the Gateway's READY
	log    func(string)
}

// SetLog sets where the connector reports what it had to drop; the hub sets it to its own Log.
func (d *Discord) SetLog(f func(string)) {
	d.mu.Lock()
	d.log = f
	d.mu.Unlock()
}

// deliver hands in to Receive, waiting up to BufferWait while the buffer is full; past that the
// event is dropped and logged rather than stalling the Gateway (heartbeats share this reader).
func (d *Discord) deliver(g *dgw, in Inbound) {
	select {
	case g.in <- in:
		return
	default:
	}
	wait := d.BufferWait
	if wait <= 0 {
		wait = 10 * time.Second
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case g.in <- in:
	case <-g.done:
	case <-t.C:
		d.mu.Lock()
		log := d.log
		d.mu.Unlock()
		if log != nil {
			log("connect discord: event buffer full for " + wait.String() + ", dropped one inbound event")
		}
	}
}

// dgw is one live Gateway connection; its reader fills in and ends with err.
type dgw struct {
	ws   *wsConn
	in   chan Inbound
	done chan struct{}
	err  error
}

// MultiSelect: a multi-select decision is one string select menu (max_values > 1).
func (d *Discord) MultiSelect() bool { return true }

func (d *Discord) scrub(s string) string {
	if d.Token != "" {
		s = strings.ReplaceAll(s, d.Token, "<token>")
	}
	return text.Clean(s)
}

func (d *Discord) poll() time.Duration {
	if d.Poll > 0 {
		return d.Poll
	}
	return 25 * time.Second
}

func (d *Discord) call(ctx context.Context, method, path string, body, out any) error {
	for try := 0; ; try++ {
		wait, err := d.call1(ctx, method, path, body, out)
		if wait == 0 || !rateLimited(ctx, wait, try) {
			return err
		}
	}
}

func (d *Discord) call1(ctx context.Context, method, path string, body, out any) (time.Duration, error) {
	cl := d.Client
	if cl == nil {
		cl = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var rd io.Reader
	ctype := "application/json"
	if u, ok := body.(upload); ok {
		p, _ := json.Marshal(u.payload)
		var b []byte
		for i := range u.files {
			u.files[i].field = "files[" + strconv.Itoa(i) + "]"
		}
		ctype, b = forms(map[string]string{"payload_json": string(p)}, u.files)
		rd = bytes.NewReader(b)
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	base := d.API
	if base == "" {
		base = DiscordAPI
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return 0, errors.New("discord: bad request")
	}
	req.Header.Set("Authorization", "Bot "+d.Token)
	req.Header.Set("User-Agent", "DiscordBot (https://github.com/Zovaris/smithy, 1)")
	if body != nil {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := cl.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("discord %s: %s", routeOf(path), d.scrub(err.Error()))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var r struct {
			Message    string  `json:"message"`
			RetryAfter float64 `json:"retry_after"`
		}
		_ = json.Unmarshal(b, &r)
		var wait time.Duration
		if resp.StatusCode == http.StatusTooManyRequests {
			wait = max(time.Duration(r.RetryAfter*float64(time.Second)), time.Second)
		}
		err := fmt.Errorf("discord %s %s: HTTP %d %s", method, routeOf(path), resp.StatusCode, d.scrub(r.Message))
		if resp.StatusCode == http.StatusUnauthorized {
			err = refused{err}
		} else if wait == 0 && resp.StatusCode/100 == 4 {
			err = rejected{err}
		}
		return wait, err
	}
	if out != nil && len(b) > 0 {
		return 0, json.Unmarshal(b, out)
	}
	return 0, nil
}

// upload is a message with files.
type upload struct {
	payload any
	files   []part
}

// routeOf keeps a path's shape for errors without ids or interaction tokens.
func routeOf(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		if snowflakeRe.MatchString(s) || len(s) > 30 {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

// StartChat starts a public thread on the channel message that began the conversation.
func (d *Discord) StartChat(ctx context.Context, channel string, in Inbound, title string) (string, error) {
	if !snowflakeRe.MatchString(in.Ref) {
		return "", errors.New("discord: no chat message to start a thread on")
	}
	var r struct {
		ID string `json:"id"`
	}
	body := map[string]any{"name": threadName(title), "auto_archive_duration": 10080}
	if err := d.call(ctx, "POST", "/channels/"+channel+"/messages/"+in.Ref+"/threads", body, &r); err != nil {
		return "", err
	}
	if !snowflakeRe.MatchString(r.ID) {
		return "", errors.New("discord: thread without an id")
	}
	return r.ID, nil
}

// Typing shows for 10 s, or until its next message, that the bot is writing.
func (d *Discord) Typing(ctx context.Context, channel, thread string) error {
	return d.call(ctx, "POST", "/channels/"+cmp.Or(thread, channel)+"/typing", nil, nil)
}

func threadName(title string) string {
	name := []rune(text.Clean(title))
	if len(name) > 100 {
		name = name[:100]
	}
	if len(name) == 0 {
		name = []rune("smithy")
	}
	return string(name)
}

// Thread starts a public thread named after the session in channel.
func (d *Discord) Thread(ctx context.Context, channel, title string) (string, error) {
	var r struct {
		ID string `json:"id"`
	}
	body := map[string]any{"name": threadName(title), "type": 11, "auto_archive_duration": 10080}
	if err := d.call(ctx, "POST", "/channels/"+channel+"/threads", body, &r); err != nil {
		return "", err
	}
	if !snowflakeRe.MatchString(r.ID) {
		return "", errors.New("discord: thread without an id")
	}
	return r.ID, nil
}

var mdEsc = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, ">", `\>`,
	"#", `\#`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "<", `\<`, "@", "@\u200b")

func renderDiscord(n Note) string {
	head := "**" + mdEsc.Replace(text.Clip(text.Clean(n.Title), 200)) + "**"
	if tag := tgTag[n.Kind]; tag != "" {
		head = "`" + tag + "`  " + head
	}
	if n.Kind == KindChat && n.Title == "" && n.URL == "" {
		return text.Clip(chatDiscord(n.Text), 2000)
	}
	var lines []string
	if n.Title != "" {
		lines = append(lines, head)
	}
	for _, l := range strings.Split(n.Text, "\n") {
		if l = strings.TrimRight(text.Clean(l), " \t"); strings.TrimSpace(l) != "" || n.Kind == KindChat {
			lines = append(lines, mdEsc.Replace(text.Clip(l, lineCap(n))))
		}
	}
	if u, err := url.Parse(n.URL); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		s := u.String()
		if !strings.ContainsAny(s, "<> ") && len(s) <= 500 {
			lines = append(lines, "<"+s+">")
		}
	}
	return text.Clip(strings.Join(lines, "\n"), 2000)
}

func (d *Discord) message(n Note, buttons []Button) map[string]any {
	var rows []map[string]any
	var row []map[string]any
	if n.Multi && len(buttons) > 1 {
		var opts []map[string]any
		for i, b := range buttons {
			if i == 25 {
				break
			}
			label := text.Clip(text.Clean(b.Label), 100)
			if label == "" {
				label = "-"
			}
			opts = append(opts, map[string]any{"label": label, "value": b.Data})
		}
		hd, _, _ := strings.Cut(buttons[0].Data, ":")
		sel := map[string]any{"type": 3, "custom_id": hd + ":multi", "options": opts, "min_values": 1,
			"max_values": len(opts), "placeholder": "Pick any"}
		row = []map[string]any{sel}
		buttons = nil
	}
	for i, b := range buttons {
		if i == 25 {
			break
		}
		row = append(row, map[string]any{"type": 2, "style": 1, "label": text.Clip(text.Clean(b.Label), 80), "custom_id": b.Data})
		if len(row) == 5 {
			rows = append(rows, map[string]any{"type": 1, "components": row})
			row = nil
		}
	}
	if row != nil {
		rows = append(rows, map[string]any{"type": 1, "components": row})
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"content": renderDiscord(n), "components": rows,
		"allowed_mentions": map[string]any{"parse": []string{}}, "flags": 1 << 2}
}

// Send posts n in thread ("" is channel itself) with one button per option. The ref is
// channel/message, a thread being a channel of its own on Discord. A file goes with the message, or
// before it as text when the bot may not attach files.
func (d *Discord) Send(ctx context.Context, channel, thread string, n Note, buttons []Button) (string, error) {
	ch := cmp.Or(thread, channel)
	if !snowflakeRe.MatchString(ch) {
		return "", errors.New("discord: bad channel id")
	}
	var r struct {
		ID string `json:"id"`
	}
	post := func(body any) error { return d.call(ctx, "POST", "/channels/"+ch+"/messages", body, &r) }
	msg := d.message(n, buttons)
	var err error
	if len(n.Media) > 0 {
		files, left := readMedia(n.Media)
		n.Text = notSent(n.Text, left)
		msg = d.message(n, buttons)
		if len(files) > 0 {
			err = post(upload{msg, files})
		}
		if len(files) == 0 || isRejected(err) {
			n.Text = notSent(n.Text, len(files))
			err = post(d.message(n, buttons))
		}
	} else if n.File == nil {
		err = post(msg)
	} else if err = post(upload{msg, []part{{"", n.File.Name, []byte(n.File.Text)}}}); isRejected(err) { // a bot invited without Attach Files
		fits := func(p Note) bool { return len([]rune(renderDiscord(p))) < 1950 }
		if err = sendPages(ctx, *n.File, fits, func(_ context.Context, p Note) error { return post(d.message(p, nil)) }); err == nil {
			err = post(msg)
		}
	}
	if err != nil {
		return "", err
	}
	if !snowflakeRe.MatchString(r.ID) {
		return "", errors.New("discord: message without an id")
	}
	return ch + "/" + r.ID, nil
}

// Update replaces the text of message ref and removes its buttons.
func (d *Discord) Update(ctx context.Context, _, ref string, n Note) error {
	ch, id, ok := strings.Cut(ref, "/")
	if !ok || !snowflakeRe.MatchString(ch) || !snowflakeRe.MatchString(id) {
		return errors.New("discord: bad message ref")
	}
	return d.call(ctx, "PATCH", "/channels/"+ch+"/messages/"+id, d.message(n, nil), nil)
}

type dUser struct {
	ID     string `json:"id"`
	Bot    bool   `json:"bot"`
	Name   string `json:"username"`
	Global string `json:"global_name"`
}

func (u dUser) name() string { return cmp.Or(u.Global, u.Name) }

type dEvent struct {
	Op int             `json:"op"`
	S  *int64          `json:"s"`
	T  string          `json:"t"`
	D  json.RawMessage `json:"d"`
}

// from is where an event in place (a channel or a thread) of guild came from: the channel, or ""
// for a thread, whose channel the hub knows. ok is false when it must not count.
func (d *Discord) from(guild, place string, u dUser) (channel string, ok bool) {
	if u.Bot || guild == "" || !snowflakeRe.MatchString(place) {
		return "", false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if hasChannel(d.Channels, place) {
		return place, d.guilds[place] == guild && heard(d.Channels, place, u.ID)
	}
	for _, g := range d.guilds {
		if g == guild {
			return "", heard(d.Channels, "", u.ID)
		}
	}
	return "", false
}

// resolve looks up the guild of each channel that has none yet. A channel the bot cannot read is
// logged once and stays unheard; the error is none of them being readable.
func (d *Discord) resolve(ctx context.Context) error {
	var first error
	for _, c := range d.Channels {
		d.mu.Lock()
		known := d.guilds[c.ID] != ""
		d.mu.Unlock()
		if known {
			continue
		}
		var ch struct {
			Guild string `json:"guild_id"`
		}
		err := d.call(ctx, "GET", "/channels/"+c.ID, nil, &ch)
		if err == nil && !snowflakeRe.MatchString(ch.Guild) {
			err = errors.New("discord: " + c.ID + " is not a server channel")
		}
		d.mu.Lock()
		if err == nil {
			if d.guilds == nil {
				d.guilds = map[string]string{}
			}
			d.guilds[c.ID] = ch.Guild
			delete(d.deaf, c.ID)
		} else if d.deaf[c.ID] == "" {
			if d.deaf == nil {
				d.deaf = map[string]string{}
			}
			d.deaf[c.ID] = err.Error()
			if d.log != nil {
				d.log("connect discord: channel " + c.Name + " is not heard: " + err.Error())
			}
		}
		d.mu.Unlock()
		if err != nil && first == nil {
			first = err
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lookup = time.Now()
	if len(d.guilds) > 0 {
		return nil
	}
	return first
}

// Deaf is why a channel cannot be read, by its id.
func (d *Discord) Deaf() map[string]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.deaf)
}

var discordNameRe = lazyre.Lazy(`<@!?([0-9]+)>`)

// others reports whether content names an account that is not this bot.
func (d *Discord) others(content string) bool {
	d.mu.Lock()
	me := d.me
	d.mu.Unlock()
	return slices.ContainsFunc(discordNameRe.FindAllStringSubmatch(content, -1), func(m []string) bool { return m[1] != me })
}

// gone is a Gateway connection's end; the close codes that no retry mends are the bot's to fix.
func (d *Discord) gone(err error) error {
	var code wsframe.Closed
	switch errors.As(err, &code); code {
	case 4004:
		return refused{errors.New("discord gateway: authentication failed")}
	case 4014:
		return refused{errors.New("discord gateway: turn on Message Content Intent in the bot's settings")}
	}
	return errors.New("discord gateway: " + d.scrub(err.Error()))
}

// mention is the bot's mention as content spells it, "" when it is not mentioned.
func (d *Discord) mention(content string) string {
	d.mu.Lock()
	me := d.me
	d.mu.Unlock()
	if me == "" {
		return ""
	}
	for _, m := range []string{"<@" + me + ">", "<@!" + me + ">"} {
		if strings.Contains(content, m) {
			return m
		}
	}
	return ""
}

// connect opens the Gateway, identifies and starts the reader and the heartbeat.
func (d *Discord) connect(ctx context.Context) (*dgw, error) {
	if err := d.resolve(ctx); err != nil {
		return nil, err
	}
	gwURL := d.Gateway
	if gwURL == "" {
		gwURL = DiscordGateway
	}
	gu, err := url.Parse(gwURL)
	if err != nil || (gu.Scheme != "wss" && gu.Scheme != "ws") || gu.Host == "" {
		return nil, errors.New("discord gateway: bad url")
	}
	ws, err := wsDial(ctx, gu)
	if err != nil {
		return nil, fmt.Errorf("discord gateway: %s", d.scrub(err.Error()))
	}
	b, err := ws.Read(time.Now().Add(15 * time.Second))
	var hello struct {
		Op int `json:"op"`
		D  struct {
			Interval int64 `json:"heartbeat_interval"`
		} `json:"d"`
	}
	if err != nil || json.Unmarshal(b, &hello) != nil || hello.Op != 10 || hello.D.Interval <= 0 {
		ws.Close()
		return nil, errors.New("discord gateway: no hello")
	}
	id, _ := json.Marshal(map[string]any{"op": 2, "d": map[string]any{"token": d.Token, "intents": discordIntents,
		"properties": map[string]string{"os": "linux", "browser": "smithy", "device": "smithy"}}})
	if err := ws.WriteText(id); err != nil {
		ws.Close()
		return nil, errors.New("discord gateway: identify failed")
	}
	g := &dgw{ws: ws, in: make(chan Inbound, 64), done: make(chan struct{})}
	var seq struct {
		sync.Mutex
		n     *int64
		acked bool
	}
	seq.acked = true
	beat := func() error {
		seq.Lock()
		p, _ := json.Marshal(map[string]any{"op": 1, "d": seq.n})
		seq.acked = false
		seq.Unlock()
		return ws.WriteText(p)
	}
	go func() {
		t := time.NewTicker(time.Duration(hello.D.Interval) * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-g.done:
				return
			case <-t.C:
				seq.Lock()
				ok := seq.acked
				seq.Unlock()
				if !ok || beat() != nil {
					ws.Close()
					return
				}
			}
		}
	}()
	go func() {
		defer close(g.done)
		for {
			b, err := ws.Read(time.Time{})
			if err != nil {
				g.err = d.gone(err)
				ws.Close()
				return
			}
			var ev dEvent
			if json.Unmarshal(b, &ev) != nil {
				continue
			}
			switch ev.Op {
			case 0:
				if ev.S != nil {
					seq.Lock()
					seq.n = ev.S
					seq.Unlock()
				}
				if in, ok := d.event(ev, g.done); ok {
					d.deliver(g, in)
				}
			case 1:
				_ = beat()
			case 11:
				seq.Lock()
				seq.acked = true
				seq.Unlock()
			case 7, 9:
				g.err = errors.New("discord gateway: reconnect asked")
				ws.Close()
				return
			}
		}
	}()
	return g, nil
}

// event turns a dispatch into an Inbound: a thread reply or a button press. A press is
// acknowledged (deferred update) whether it counts or not, so the client stops its spinner.
func (d *Discord) event(ev dEvent, done <-chan struct{}) (Inbound, bool) {
	switch ev.T {
	case "READY":
		var r struct {
			User dUser `json:"user"`
		}
		if json.Unmarshal(ev.D, &r) == nil && snowflakeRe.MatchString(r.User.ID) {
			d.mu.Lock()
			d.me = r.User.ID
			d.mu.Unlock()
		}
	case "MESSAGE_CREATE":
		var m struct {
			ID      string `json:"id"`
			Channel string `json:"channel_id"`
			Ref     *struct {
				Message string `json:"message_id"`
				Channel string `json:"channel_id"`
			} `json:"message_reference"`
			Guild   string `json:"guild_id"`
			Author  dUser  `json:"author"`
			Content string `json:"content"`
			Hook    string `json:"webhook_id"`
		}
		if json.Unmarshal(ev.D, &m) != nil || m.Hook != "" || m.Content == "" {
			return Inbound{}, false
		}
		ch, ok := d.from(m.Guild, m.Channel, m.Author)
		if !ok {
			return Inbound{}, false
		}
		in := Inbound{Channel: ch, Text: text.Clip(m.Content, 4000), Mention: d.mention(m.Content), Others: d.others(m.Content), By: m.Author.ID, Name: m.Author.name(), At: m.Channel + "/" + m.ID}
		if ch == "" {
			in.Thread = m.Channel
		} else {
			in.Ref = m.ID
		}
		if m.Ref != nil && snowflakeRe.MatchString(m.Ref.Message) && snowflakeRe.MatchString(m.Ref.Channel) {
			in.ReplyTo = m.Ref.Channel + "/" + m.Ref.Message
		}
		return in, true
	case "INTERACTION_CREATE":
		var it struct {
			ID     string `json:"id"`
			Token  string `json:"token"`
			Type   int    `json:"type"`
			Guild  string `json:"guild_id"`
			Member *struct {
				User dUser `json:"user"`
			} `json:"member"`
			Data struct {
				Custom string   `json:"custom_id"`
				Kind   int      `json:"component_type"`
				Values []string `json:"values"`
			} `json:"data"`
			Message *struct {
				ID      string `json:"id"`
				Channel string `json:"channel_id"`
			} `json:"message"`
		}
		if json.Unmarshal(ev.D, &it) != nil || it.Type != 3 {
			return Inbound{}, false
		}
		if snowflakeRe.MatchString(it.ID) && itokenRe.MatchString(it.Token) {
			go func(path string) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				select {
				case <-done:
					return
				default:
				}
				go func() {
					select {
					case <-done:
						cancel()
					case <-ctx.Done():
					}
				}()
				_ = d.call(ctx, "POST", path, map[string]int{"type": 6}, nil)
			}("/interactions/" + it.ID + "/" + it.Token + "/callback")
		}
		if it.Member == nil || it.Message == nil || len(it.Data.Custom) > 100 {
			return Inbound{}, false
		}
		ch, ok := d.from(it.Guild, it.Message.Channel, it.Member.User)
		if !ok {
			return Inbound{}, false
		}
		in := Inbound{Channel: ch, Ref: it.Message.Channel + "/" + it.Message.ID, By: it.Member.User.ID, Name: it.Member.User.name()}
		if ch == "" {
			in.Thread = it.Message.Channel
		}
		if it.Data.Kind == 3 {
			if len(it.Data.Values) == 0 || len(it.Data.Values) > 25 {
				return Inbound{}, false
			}
			for _, v := range it.Data.Values {
				if len(v) > 100 || strings.Contains(v, ",") {
					return Inbound{}, false
				}
			}
			in.Picks = strings.Join(it.Data.Values, ",")
			return in, true
		}
		in.Button = it.Data.Custom
		return in, true
	}
	return Inbound{}, false
}

// Close ends the Gateway connection and returns what it had received.
func (d *Discord) Close() (left []Inbound) {
	d.mu.Lock()
	g := d.gw
	d.gw = nil
	d.mu.Unlock()
	if g == nil {
		return nil
	}
	g.ws.Close()
	for {
		select {
		case in := <-g.in:
			left = append(left, in)
			continue
		default:
		}
		select {
		case in := <-g.in:
			left = append(left, in)
		case <-g.done:
			if len(g.in) == 0 {
				return left
			}
		}
	}
}

// Receive waits up to Poll for thread replies and button presses, (re)connecting the Gateway.
func (d *Discord) Receive(ctx context.Context) ([]Inbound, error) {
	d.mu.Lock()
	g := d.gw
	d.mu.Unlock()
	if g == nil {
		var err error
		if g, err = d.connect(ctx); err != nil {
			return nil, err
		}
		d.mu.Lock()
		d.gw = g
		d.mu.Unlock()
	}
	d.mu.Lock()
	again := len(d.guilds) < len(d.Channels) && time.Since(d.lookup) > time.Minute
	d.mu.Unlock()
	if again {
		_ = d.resolve(ctx)
	}
	t := time.NewTimer(d.poll())
	defer t.Stop()
	var out []Inbound
	for {
		select {
		case in := <-g.in:
			out = append(out, in)
			if len(g.in) == 0 {
				return out, nil
			}
		case <-g.done:
			d.mu.Lock()
			d.gw = nil
			d.mu.Unlock()
			for len(g.in) > 0 {
				out = append(out, <-g.in)
			}
			if len(out) > 0 {
				return out, nil
			}
			return nil, g.err
		case <-ctx.Done():
			return append(out, d.Close()...), nil
		case <-t.C:
			return out, nil
		}
	}
}
