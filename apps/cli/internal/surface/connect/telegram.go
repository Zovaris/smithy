package connect

import (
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

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TelegramAPI is the Bot API origin (a var for tests only, never a setting, so a config edit
// can't send the token elsewhere).
var TelegramAPI = "https://api.telegram.org"

// Telegram is one bot over the Bot API: forum topics and inline-keyboard buttons in each of
// Channels (supergroups with topics on), and one getUpdates loop for what comes back. Only updates
// from one of Channels and from a user that channel lists count.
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
	me         string // the bot's username, asked only when a channel's trigger is tag
}

func (t *Telegram) loadOffset() {
	if t.loaded || t.OffsetFile == "" {
		return
	}
	t.loaded = true
	if b, err := os.ReadFile(t.OffsetFile); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil && n > t.offset {
			t.offset = n
		}
	}
}

func (t *Telegram) saveOffset() {
	if t.OffsetFile == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(t.OffsetFile), 0o700) != nil {
		return
	}
	tmp := t.OffsetFile + ".tmp"
	if os.WriteFile(tmp, []byte(strconv.FormatInt(t.offset, 10)+"\n"), 0o600) == nil {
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
	for try := 0; ; try++ {
		wait, err := t.call1(ctx, method, form, out)
		if wait == 0 || !rateLimited(ctx, wait, try) {
			return err
		}
	}
}

func (t *Telegram) call1(ctx context.Context, method string, form url.Values, out any) (time.Duration, error) {
	base := t.Base
	if base == "" {
		base = TelegramAPI
	}
	cl := t.Client
	if cl == nil {
		cl = &http.Client{Timeout: t.poll() + 15*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/bot"+t.Token+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, errors.New("telegram: bad request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
		return wait, fmt.Errorf("telegram %s: HTTP %d %s", method, resp.StatusCode, t.scrub(r.Desc))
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

func (t *Telegram) topic(ctx context.Context, chat, title string) (string, error) {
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

// Send posts n in thread ("" is the chat's main topic) with one button per option.
func (t *Telegram) Send(ctx context.Context, chat, thread string, n Note, buttons []Button) (string, error) {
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
func (t *Telegram) Buttons(ctx context.Context, chat, ref string, buttons []Button) error {
	return t.call(ctx, "editMessageReplyMarkup", url.Values{"chat_id": {chat}, "message_id": {ref}, "reply_markup": {tgKeyboard(buttons)}}, nil)
}

// Update replaces the text of message ref and removes its buttons.
func (t *Telegram) Update(ctx context.Context, chat, ref string, n Note) error {
	form := url.Values{"chat_id": {chat}, "message_id": {ref}, "text": {render(n)}, "parse_mode": {"HTML"},
		"link_preview_options": {`{"is_disabled":true}`}}
	return t.call(ctx, "editMessageText", form, nil)
}

type tgUser struct {
	ID    int64 `json:"id"`
	IsBot bool  `json:"is_bot"`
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

// learnName asks once who the bot is, for mentions; until it works the other tags still count.
func (t *Telegram) learnName(ctx context.Context) {
	if t.me != "" || !slices.ContainsFunc(t.Channels, func(c Channel) bool { return c.Trigger == TriggerTag }) {
		return
	}
	var me struct {
		Username string `json:"username"`
	}
	if t.call(ctx, "getMe", url.Values{}, &me) == nil {
		t.me = me.Username
	}
}

// Receive long-polls getUpdates once: topic and main-chat messages and button presses from Channels.
// Every button press is acknowledged so the client stops its spinner, kept or not.
func (t *Telegram) Receive(ctx context.Context) ([]Inbound, error) {
	t.loadOffset()
	t.learnName(ctx)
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
				if chat := strconv.FormatInt(m.Chat.ID, 10); t.allowed(chat, u.Callback.From) {
					out = append(out, Inbound{Channel: chat, Button: u.Callback.Data, Ref: strconv.FormatInt(m.ID, 10), By: strconv.FormatInt(u.Callback.From.ID, 10)})
				}
			}
		case u.Message != nil:
			m := u.Message
			chat := strconv.FormatInt(m.Chat.ID, 10)
			if m.Text == "" || !t.allowed(chat, m.From) {
				continue
			}
			in := Inbound{Channel: chat, Text: text.Clip(m.Text, 4000), Mention: t.mention(m.Text), Ref: strconv.FormatInt(m.ID, 10), By: strconv.FormatInt(m.From.ID, 10)}
			if m.IsTopic && m.Thread != 0 {
				in.Thread = strconv.FormatInt(m.Thread, 10)
			}
			if m.Reply != nil && m.Reply.ID != 0 && m.Reply.ID != m.Thread {
				in.ReplyTo = strconv.FormatInt(m.Reply.ID, 10)
			}
			out = append(out, in)
		}
	}
	return out, nil
}
