package connect

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TelegramAPI is the Bot API origin (a var for tests only, never a setting, so a config edit
// can't send the token elsewhere).
var TelegramAPI = "https://api.telegram.org"

// Telegram is one bot over the Bot API: forum topics and inline-keyboard buttons in each of
// Channels (supergroups with topics on), and one getUpdates loop for what comes back. Only updates
// from one of Channels and from a user that channel lists count. A channel can also be one topic of a
// group, "<group>/<topic>": Telegram has no threads inside a topic, so all of it is one conversation.
type Telegram struct {
	Base, Token string
	Channels    []Channel
	// Poll is the getUpdates long-poll timeout (default 25 s).
	Poll   time.Duration
	Client *http.Client
	// OffsetFile keeps the getUpdates offset across restarts ("" keeps it in memory only).
	OffsetFile string
	offset     int64
	loaded     bool
	me         string // the bot's username, asked only when a channel's trigger is tag or it is shared
}

func (t *Telegram) loadOffset() {
	if t.loaded || t.OffsetFile == "" {
		return
	}
	t.loaded = true
	b, err := os.ReadFile(t.OffsetFile)
	if err != nil {
		return
	}
	// "<offset> <bot id>". Update ids are each bot's own: another bot's offset would skip messages.
	num, id, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	if n, err := strconv.ParseInt(num, 10, 64); err == nil && n > t.offset && (id == "" || id == t.id()) {
		t.offset = n
	}
}

// id is the bot's own id, the public half of its token.
func (t *Telegram) id() string {
	id, _, _ := strings.Cut(t.Token, ":")
	return id
}

func (t *Telegram) saveOffset() {
	if t.OffsetFile == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(t.OffsetFile), 0o700) != nil {
		return
	}
	tmp := t.OffsetFile + ".tmp"
	if os.WriteFile(tmp, []byte(strconv.FormatInt(t.offset, 10)+" "+t.id()+"\n"), 0o600) == nil {
		_ = os.Rename(tmp, t.OffsetFile)
	}
}

func (t *Telegram) scrub(s string) string {
	if t.Token != "" {
		s = strings.ReplaceAll(s, t.Token, "<token>")
		if _, sec, ok := strings.Cut(t.Token, ":"); ok && sec != "" {
			s = strings.ReplaceAll(s, sec, "<token>")
		}
	}
	return text.Clean(s)
}

// MaxRetryAfter caps how long one call waits on a rate limit (HTTP 429) before it gives up and
// leaves the note to the hub's retry queue.
const MaxRetryAfter = time.Minute

// rateLimited waits d (at most MaxRetryAfter) when a call was rate limited; false means give up.
func rateLimited(ctx context.Context, d time.Duration, try int) bool {
	if try >= 3 || d > MaxRetryAfter {
		return false
	}
	d = max(d, time.Second)
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (t *Telegram) call(ctx context.Context, method string, form url.Values, out any) error {
	return t.post(ctx, method, "application/x-www-form-urlencoded", []byte(form.Encode()), out)
}

func (t *Telegram) post(ctx context.Context, method, ctype string, body []byte, out any) error {
	for try := 0; ; try++ {
		wait, err := t.call1(ctx, method, ctype, body, out)
		if wait == 0 || !rateLimited(ctx, wait, try) {
			return err
		}
	}
}

func (t *Telegram) call1(ctx context.Context, method, ctype string, body []byte, out any) (time.Duration, error) {
	base := t.Base
	if base == "" {
		base = TelegramAPI
	}
	cl := t.Client
	if cl == nil {
		cl = &http.Client{Timeout: t.poll() + 15*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/bot"+t.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("telegram: bad request")
	}
	req.Header.Set("Content-Type", ctype)
	resp, err := cl.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("telegram %s: %s", method, t.scrub(err.Error()))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r struct {
		OK     bool            `json:"ok"`
		Desc   string          `json:"description"`
		Result json.RawMessage `json:"result"`
		Params struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(b, &r) != nil || !r.OK {
		var wait time.Duration
		if resp.StatusCode == http.StatusTooManyRequests {
			wait = max(time.Duration(r.Params.RetryAfter)*time.Second, time.Second)
		}
		err := fmt.Errorf("telegram %s: HTTP %d %s", method, resp.StatusCode, t.scrub(r.Desc))
		// A token of the wrong shape or of a deleted bot is a 404 on every method.
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
			err = refused{err}
		} else if wait == 0 && resp.StatusCode/100 == 4 {
			err = rejected{err}
		}
		return wait, err
	}
	if out != nil {
		return 0, json.Unmarshal(r.Result, out)
	}
	return 0, nil
}

func (t *Telegram) poll() time.Duration {
	if t.Poll > 0 {
		return t.Poll
	}
	return 25 * time.Second
}

// StartChat makes a topic in channel for a conversation started in its General topic.
func (t *Telegram) StartChat(ctx context.Context, channel string, _ Inbound, title string) (string, error) {
	return t.topic(ctx, channel, title)
}

// Thread creates a forum topic named after the session.
func (t *Telegram) Thread(ctx context.Context, channel, title string) (string, error) {
	return t.topic(ctx, channel, title)
}

// spot is the group of channel, and the topic to write in: thread, else the channel's own.
func spot(channel, thread string) (chat, topic string) {
	chat, own, _ := strings.Cut(channel, "/")
	return chat, cmp.Or(thread, own)
}

func (t *Telegram) topic(ctx context.Context, channel, title string) (string, error) {
	chat, own := spot(channel, "")
	if own != "" {
		return own, nil
	}
	var r struct {
		ID int64 `json:"message_thread_id"`
	}
	name := []rune(text.Clean(title))
	if len(name) > 120 {
		name = name[:120]
	}
	if len(name) == 0 {
		name = []rune("smithy")
	}
	if err := t.call(ctx, "createForumTopic", url.Values{"chat_id": {chat}, "name": {string(name)}}, &r); err != nil {
		return "", err
	}
	return strconv.FormatInt(r.ID, 10), nil
}

var tgEsc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

var tgTag = map[string]string{"pr_ready": "READY", "blocked": "BLOCKED", "stuck": "STUCK", "decision": "DECIDE",
	"orchestrator_failed": "FAILED", "serve_down": "STOPPED", "cap_reached": "CAP", "limited": "LIMITED", "spec_written": "SPEC", "spec_failed": "FAILED", "pr_merged": "MERGED", "ci_red": "CI RED"}

// lineCap is the most runes kept of one line of n's text: a chat answer keeps whole lines.
func lineCap(n Note) int {
	if n.Kind == KindChat {
		return ChatChunk
	}
	return 500
}

func render(n Note) string {
	head := "<b>" + tgEsc(text.Clip(text.Clean(n.Title), 200)) + "</b>"
	if tag := tgTag[n.Kind]; tag != "" {
		head = "<code>" + tag + "</code>  " + head
	}
	if n.Kind == KindChat && n.Title == "" && n.URL == "" {
		return chatTelegram(n.Text)
	}
	var lines []string
	if n.Title != "" {
		lines = append(lines, head)
	}
	for _, l := range strings.Split(n.Text, "\n") {
		if l = strings.TrimRight(text.Clean(l), " \t"); strings.TrimSpace(l) != "" || n.Kind == KindChat {
			lines = append(lines, tgEsc(text.Clip(l, lineCap(n))))
		}
	}
	if u, err := url.Parse(n.URL); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		lines = append(lines, `<a href="`+tgEsc(strings.ReplaceAll(u.String(), `"`, "%22"))+`">`+tgEsc(text.Clip(u.String(), 120))+"</a>")
	}
	return strings.Join(lines, "\n")
}

// Send posts n in thread ("" is the chat's main topic) with one button per option. A file
// goes first, as a document (a caption is too short for a decision), or as text where the bot may not
// send one.
func (t *Telegram) Send(ctx context.Context, channel, thread string, n Note, buttons []Button) (string, error) {
	chat, thread := spot(channel, thread)
	if n.File != nil {
		fields := map[string]string{"chat_id": chat}
		if thread != "" {
			fields["message_thread_id"] = thread
		}
		ctype, body := form(fields, "document", *n.File)
		err := t.post(ctx, "sendDocument", ctype, body, nil)
		if isRejected(err) {
			err = sendPages(ctx, *n.File, func(p Note) bool { return len([]rune(render(p))) < 4000 }, func(ctx context.Context, p Note) error {
				_, err := t.Send(ctx, chat, thread, p, nil)
				return err
			})
		}
		if err != nil {
			return "", err
		}
	}
	files, left := readMedia(n.Media)
	for _, f := range files {
		fields, method := map[string]string{"chat_id": chat}, "sendDocument"
		if f.field = "document"; slices.Contains([]string{".png", ".jpg", ".jpeg"}, strings.ToLower(filepath.Ext(f.name))) {
			method, f.field = "sendPhoto", "photo"
		}
		if thread != "" {
			fields["message_thread_id"] = thread
		}
		ctype, body := forms(fields, []part{f})
		err := t.post(ctx, method, ctype, body, nil)
		if isRejected(err) && method == "sendPhoto" { // too long or too wide for a photo
			f.field = "document"
			ctype, body = forms(fields, []part{f})
			err = t.post(ctx, "sendDocument", ctype, body, nil)
		}
		if isRejected(err) {
			left++
		} else if err != nil {
			return "", err
		}
	}
	n.Text = notSent(n.Text, left)
	form := url.Values{"chat_id": {chat}, "text": {render(n)}, "parse_mode": {"HTML"}, "link_preview_options": {`{"is_disabled":true}`}}
	if thread != "" {
		form.Set("message_thread_id", thread)
	}
	if len(buttons) > 0 {
		form.Set("reply_markup", tgKeyboard(buttons))
	}
	var r struct {
		ID int64 `json:"message_id"`
	}
	if err := t.call(ctx, "sendMessage", form, &r); err != nil {
		return "", err
	}
	return strconv.FormatInt(r.ID, 10), nil
}

// Typing shows for 5 s, or until its next message, that the bot is writing.
func (t *Telegram) Typing(ctx context.Context, channel, thread string) error {
	chat, thread := spot(channel, thread)
	form := url.Values{"chat_id": {chat}, "action": {"typing"}}
	if thread != "" {
		form.Set("message_thread_id", thread)
	}
	return t.call(ctx, "sendChatAction", form, nil)
}

// tgKeyboard is an inline keyboard with one button per row.
func tgKeyboard(buttons []Button) string {
	type kb struct {
		Text string `json:"text"`
		Data string `json:"callback_data"`
	}
	var rows [][]kb
	for _, b := range buttons {
		rows = append(rows, []kb{{Text: text.Clip(text.Clean(b.Label), 60), Data: b.Data}})
	}
	mk, _ := json.Marshal(map[string]any{"inline_keyboard": rows})
	return string(mk)
}

// Buttons replaces message ref's buttons (Telegram has no multi-select: the hub toggles ☐/☑).
func (t *Telegram) Buttons(ctx context.Context, channel, ref string, buttons []Button) error {
	chat, _ := spot(channel, "")
	return t.call(ctx, "editMessageReplyMarkup", url.Values{"chat_id": {chat}, "message_id": {ref}, "reply_markup": {tgKeyboard(buttons)}}, nil)
}

// Update replaces the text of message ref and removes its buttons.
func (t *Telegram) Update(ctx context.Context, channel, ref string, n Note) error {
	chat, _ := spot(channel, "")
	form := url.Values{"chat_id": {chat}, "message_id": {ref}, "text": {render(n)}, "parse_mode": {"HTML"},
		"link_preview_options": {`{"is_disabled":true}`}}
	return t.call(ctx, "editMessageText", form, nil)
}

type tgUser struct {
	ID    int64  `json:"id"`
	IsBot bool   `json:"is_bot"`
	Name  string `json:"first_name"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

type tgMessage struct {
	ID      int64  `json:"message_id"`
	Thread  int64  `json:"message_thread_id"`
	IsTopic bool   `json:"is_topic_message"`
	From    tgUser `json:"from"`
	Chat    tgChat `json:"chat"`
	Text    string `json:"text"`
	Reply   *struct {
		ID int64 `json:"message_id"`
	} `json:"reply_to_message"`
}

type tgUpdate struct {
	ID       int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
	Callback *struct {
		ID      string     `json:"id"`
		From    tgUser     `json:"from"`
		Data    string     `json:"data"`
		Message *tgMessage `json:"message"`
	} `json:"callback_query"`
}

func (t *Telegram) allowed(chat string, u tgUser) bool {
	return !u.IsBot && heard(t.Channels, chat, strconv.FormatInt(u.ID, 10))
}

// place is where m was written: its topic when that is a channel of its own, else the group.
func (t *Telegram) place(m *tgMessage) (channel, thread string) {
	channel = strconv.FormatInt(m.Chat.ID, 10)
	if !m.IsTopic || m.Thread == 0 {
		return channel, ""
	}
	thread = strconv.FormatInt(m.Thread, 10)
	if own := channel + "/" + thread; hasChannel(t.Channels, own) {
		channel = own
	}
	return channel, thread
}

// mention is the bot's @username as msg spells it, "" when it is not mentioned.
func (t *Telegram) mention(msg string) string {
	at, low := "@"+strings.ToLower(t.me), strings.ToLower(msg)
	if t.me == "" || len(low) != len(msg) {
		return ""
	}
	for from := 0; ; {
		i := strings.Index(low[from:], at)
		if i < 0 {
			return ""
		}
		i, from = from+i, from+i+len(at)
		if from == len(low) || !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789_", rune(low[from])) {
			return msg[i:from]
		}
	}
}

var tgNamesRe = lazyre.Lazy(`(?:^/[A-Za-z0-9_]+|^|[^A-Za-z0-9_])@([A-Za-z][A-Za-z0-9_]{2,})`)

// others reports whether msg names an account that is not this bot (@name, /command@name).
func (t *Telegram) others(msg string) bool {
	return slices.ContainsFunc(tgNamesRe.FindAllStringSubmatch(msg, -1), func(m []string) bool { return !strings.EqualFold(m[1], t.me) })
}

// learnName asks once who the bot is, for mentions; until it works the other tags still count. In a
// shared channel the name decides whose a message is, so there the updates wait for it.
func (t *Telegram) learnName(ctx context.Context) error {
	shared := slices.ContainsFunc(t.Channels, func(c Channel) bool { return c.shared })
	if t.me != "" || !shared && !slices.ContainsFunc(t.Channels, func(c Channel) bool { return c.Trigger == TriggerTag }) {
		return nil
	}
	var me struct {
		Username string `json:"username"`
	}
	err := t.call(ctx, "getMe", url.Values{}, &me)
	if err == nil {
		t.me = me.Username
	}
	if shared {
		return err
	}
	return nil
}

// Receive long-polls getUpdates once: topic and main-chat messages and button presses from Channels.
// Every button press is acknowledged so the client stops its spinner, kept or not.
func (t *Telegram) Receive(ctx context.Context) ([]Inbound, error) {
	t.loadOffset()
	if err := t.learnName(ctx); err != nil {
		return nil, err
	}
	form := url.Values{"timeout": {strconv.Itoa(int(t.poll().Seconds()))}, "allowed_updates": {`["message","callback_query"]`}}
	if t.offset > 0 {
		form.Set("offset", strconv.FormatInt(t.offset, 10))
	}
	var ups []tgUpdate
	if err := t.call(ctx, "getUpdates", form, &ups); err != nil {
		return nil, err
	}
	var out []Inbound
	for _, u := range ups {
		if u.ID >= t.offset {
			t.offset = u.ID + 1
		}
	}
	if len(ups) > 0 {
		t.saveOffset()
	}
	for _, u := range ups {
		switch {
		case u.Callback != nil:
			_ = t.call(ctx, "answerCallbackQuery", url.Values{"callback_query_id": {u.Callback.ID}}, nil)
			if m := u.Callback.Message; m != nil && len(u.Callback.Data) <= 64 {
				if ch, thread := t.place(m); t.allowed(ch, u.Callback.From) {
					out = append(out, Inbound{Channel: ch, Thread: thread, Button: u.Callback.Data, Ref: strconv.FormatInt(m.ID, 10), By: strconv.FormatInt(u.Callback.From.ID, 10), Name: u.Callback.From.Name})
				}
			}
		case u.Message != nil:
			m := u.Message
			ch, thread := t.place(m)
			if m.Text == "" || !t.allowed(ch, m.From) {
				continue
			}
			in := Inbound{Channel: ch, Thread: thread, Text: text.Clip(m.Text, 4000), Mention: t.mention(m.Text), Others: t.others(m.Text), Ref: strconv.FormatInt(m.ID, 10), By: strconv.FormatInt(m.From.ID, 10), Name: m.From.Name, At: strconv.FormatInt(m.ID, 10)}
			if m.Reply != nil && m.Reply.ID != 0 && m.Reply.ID != m.Thread {
				in.ReplyTo = strconv.FormatInt(m.Reply.ID, 10)
			}
			out = append(out, in)
		}
	}
	return out, nil
}
