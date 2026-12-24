package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// SlackAPI is the Web API origin (a var for tests only, never a setting, so a config edit can't
// send the tokens elsewhere).
var SlackAPI = "https://slack.com/api"

// slackWSOK checks the Socket Mode URL Slack hands back (a var for tests only).
var slackWSOK = wsURLOK

// Slack is one bot over Socket Mode: threads and Block Kit buttons in each of Channels, and one
// websocket for what comes back. Token is the bot token (xoxb-), AppToken the app-level token
// (xapp-). Only events from one of Channels and from a user that channel lists count.
type Slack struct {
	Base, Token, AppToken string
	Channels              []Channel
	// Poll is how long Receive waits for an event (default 25 s).
	Poll   time.Duration
	Client *http.Client

	mu   sync.Mutex
	ws   *wsConn
	msgs chan []byte
	errs chan error
	done chan struct{}
}

// MultiSelect: a multi-select decision is one multi_static_select menu.
func (s *Slack) MultiSelect() bool { return true }

// StartChat is the thread the message that began the conversation is in, or starts.
func (s *Slack) StartChat(_ context.Context, _ string, in Inbound, _ string) (string, error) {
	if in.Thread != "" && in.Thread != ChatRoot {
		return in.Thread, nil
	}
	if in.Ref == "" {
		return "", errors.New("slack: no message to start a thread on")
	}
	return in.Ref, nil
}

func (s *Slack) scrub(v string) string {
	for _, t := range []string{s.Token, s.AppToken} {
		if t != "" {
			v = strings.ReplaceAll(v, t, "<token>")
		}
	}
	return text.Clean(v)
}

func (s *Slack) call(ctx context.Context, method, token string, body any, out any) error {
	for try := 0; ; try++ {
		wait, err := s.call1(ctx, method, token, body, out)
		if wait == 0 || !rateLimited(ctx, wait, try) {
			return err
		}
	}
}

func (s *Slack) call1(ctx context.Context, method, token string, body any, out any) (time.Duration, error) {
	base := s.Base
	if base == "" {
		base = SlackAPI
	}
	cl := s.Client
	if cl == nil {
		cl = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	verb, b := "GET", []byte(nil)
	if body != nil {
		verb = "POST"
		b, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(ctx, verb, base+"/"+method, bytes.NewReader(b))
	if err != nil {
		return 0, errors.New("slack: bad request")
	}
	if verb == "POST" {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	method, _, _ = strings.Cut(method, "?")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := cl.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("slack %s: %s", method, s.scrub(err.Error()))
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(rb, &r) != nil || !r.OK {
		var wait time.Duration
		if resp.StatusCode == http.StatusTooManyRequests {
			n, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			wait = max(time.Duration(n)*time.Second, time.Second)
		}
		err := fmt.Errorf("slack %s: HTTP %d %s", method, resp.StatusCode, s.scrub(r.Error))
		if slices.Contains([]string{"invalid_auth", "not_authed", "account_inactive", "token_revoked", "token_expired"}, r.Error) {
			err = refused{err}
		}
		return wait, err
	}
	if out != nil {
		return 0, json.Unmarshal(rb, out)
	}
	return 0, nil
}

var slackEsc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

var slackUnesc = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace

func slackText(n Note) string {
	head := "*" + slackEsc(text.Clip(strings.ReplaceAll(text.Clean(n.Title), "*", ""), 200)) + "*"
	if tag := tgTag[n.Kind]; tag != "" {
		head = "`" + tag + "`  " + head
	}
	var lines []string
	if n.Title != "" {
		lines = append(lines, head)
	}
	for _, l := range strings.Split(n.Text, "\n") {
		if l = strings.TrimRight(text.Clean(l), " \t"); strings.TrimSpace(l) != "" || n.Kind == KindChat {
			lines = append(lines, slackEsc(text.Clip(l, lineCap(n))))
		}
	}
	if u, err := url.Parse(n.URL); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		lines = append(lines, "<"+strings.NewReplacer("|", "%7C", ">", "%3E", "<", "%3C").Replace(u.String())+"|"+slackEsc(text.Clip(u.String(), 120))+">")
	}
	return text.Clip(strings.Join(lines, "\n"), 2900)
}

func slackBlocks(n Note, buttons []Button) []any {
	blocks := []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": slackText(n)}}}
	if n.Kind == KindChat && n.Title == "" && n.URL == "" {
		blocks[0] = map[string]any{"type": "markdown", "text": chatSlack(n.Text)}
	}
	if n.Multi && len(buttons) > 1 {
		var opts []any
		for i, b := range buttons {
			if i == 100 {
				break
			}
			label := text.Clip(text.Clean(b.Label), 75)
			if label == "" {
				label = "-"
			}
			opts = append(opts, map[string]any{"value": b.Data, "text": map[string]any{"type": "plain_text", "text": label}})
		}
		sel := map[string]any{"type": "multi_static_select", "action_id": "smithy_multi", "options": opts,
			"max_selected_items": len(opts), "placeholder": map[string]any{"type": "plain_text", "text": "Pick any"}}
		return append(blocks, map[string]any{"type": "actions", "elements": []any{sel}})
	}
	if len(buttons) > 0 {
		var els []any
		for i, b := range buttons {
			if i == 25 {
				break
			}
			label := text.Clip(text.Clean(b.Label), 70)
			if label == "" {
				label = "-"
			}
			els = append(els, map[string]any{"type": "button", "action_id": fmt.Sprintf("smithy_%d", i),
				"value": b.Data, "text": map[string]any{"type": "plain_text", "text": label}})
		}
		blocks = append(blocks, map[string]any{"type": "actions", "elements": els})
	}
	return blocks
}

// Thread posts a root message naming the session; its ts is the thread.
func (s *Slack) Thread(ctx context.Context, channel, title string) (string, error) {
	name := text.Clip(text.Clean(title), 120)
	if name == "" {
		name = "smithy"
	}
	var r struct {
		TS string `json:"ts"`
	}
	if err := s.call(ctx, "chat.postMessage", s.Token, map[string]any{"channel": channel, "text": "Session: " + slackEsc(name),
		"unfurl_links": false, "unfurl_media": false}, &r); err != nil {
		return "", err
	}
	return r.TS, nil
}

// Send posts n in thread ("" is the channel itself) with one button per option. A file
// goes first as text: uploading one takes an OAuth scope the app does not ask for.
func (s *Slack) Send(ctx context.Context, channel, thread string, n Note, buttons []Button) (string, error) {
	if n.File != nil {
		fits := func(p Note) bool { return len([]rune(slackText(p))) < 2800 }
		if err := sendPages(ctx, *n.File, fits, func(ctx context.Context, p Note) error {
			_, err := s.Send(ctx, channel, thread, p, nil)
			return err
		}); err != nil {
			return "", err
		}
	}
	files, left := readMedia(n.Media)
	if len(files) > 0 {
		if err := s.upload(ctx, channel, thread, files); err != nil {
			left += len(files)
		}
	}
	n.Text = notSent(n.Text, left)
	body := map[string]any{"channel": channel, "text": text.Clip(text.Clean(n.Title+" "+line(n.Text, 120)), 200), "blocks": slackBlocks(n, buttons),
		"unfurl_links": false, "unfurl_media": false}
	if thread != "" {
		body["thread_ts"] = thread
	}
	var r struct {
		TS string `json:"ts"`
	}
	if err := s.call(ctx, "chat.postMessage", s.Token, body, &r); err != nil {
		return "", err
	}
	return r.TS, nil
}

// upload shares files in one message. It needs the files:write scope; without it the note goes alone.
func (s *Slack) upload(ctx context.Context, channel, thread string, files []part) error {
	type shared struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	var done []shared
	for _, f := range files {
		var r struct {
			URL string `json:"upload_url"`
			ID  string `json:"file_id"`
		}
		q := url.Values{"filename": {f.name}, "length": {strconv.Itoa(len(f.data))}}
		if err := s.call(ctx, "files.getUploadURLExternal?"+q.Encode(), s.Token, nil, &r); err != nil {
			return err
		}
		if err := s.put(ctx, r.URL, f.data); err != nil {
			return err
		}
		done = append(done, shared{r.ID, f.name})
	}
	body := map[string]any{"files": done, "channel_id": channel}
	if thread != "" {
		body["thread_ts"] = thread
	}
	return s.call(ctx, "files.completeUploadExternal", s.Token, body, nil)
}

// put sends a file to the address Slack gave for it, which must be Slack's. No token goes with it.
func (s *Slack) put(ctx context.Context, to string, data []byte) error {
	u, err := url.Parse(to)
	if err != nil || s.Base == "" && (u.Scheme != "https" || u.Host != "slack.com" && !strings.HasSuffix(u.Host, ".slack.com")) {
		return errors.New("slack: an unexpected address for a file")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", to, bytes.NewReader(data))
	if err != nil {
		return errors.New("slack: an unexpected address for a file")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	cl := s.Client
	if cl == nil {
		cl = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return errors.New("slack: a file was not sent")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("slack: a file was not sent: HTTP %d", resp.StatusCode)
	}
	return nil
}

// Update replaces message ref and removes its buttons.
func (s *Slack) Update(ctx context.Context, channel, ref string, n Note) error {
	return s.call(ctx, "chat.update", s.Token, map[string]any{"channel": channel, "ts": ref,
		"text": text.Clip(text.Clean(n.Title), 200), "blocks": slackBlocks(n, nil)}, nil)
}

func (s *Slack) poll() time.Duration {
	if s.Poll > 0 {
		return s.Poll
	}
	return 25 * time.Second
}

func (s *Slack) connect(ctx context.Context) error {
	var r struct {
		URL string `json:"url"`
	}
	if err := s.call(ctx, "apps.connections.open", s.AppToken, map[string]any{}, &r); err != nil {
		return err
	}
	u, err := url.Parse(r.URL)
	if err != nil || !slackWSOK(u) {
		return errors.New("slack: Socket Mode returned an unexpected URL")
	}
	ws, err := wsDial(ctx, u)
	if err != nil {
		return fmt.Errorf("slack socket: %s", s.scrub(err.Error()))
	}
	msgs, errs, done := make(chan []byte, 16), make(chan error, 1), make(chan struct{})
	go func() {
		for {
			m, err := ws.Read(time.Now().Add(2 * time.Minute))
			if err != nil {
				errs <- err
				return
			}
			select {
			case msgs <- m:
			case <-done:
				return
			}
		}
	}()
	s.ws, s.msgs, s.errs, s.done = ws, msgs, errs, done
	return nil
}

func (s *Slack) drop() {
	if s.ws != nil {
		close(s.done)
		s.ws.Close()
	}
	s.ws, s.msgs, s.errs, s.done = nil, nil, nil, nil
}

// Close ends the socket. An event nobody acknowledged comes again on the next one.
func (s *Slack) Close() []Inbound {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop()
	return nil
}

type slackEnvelope struct {
	ID      string `json:"envelope_id"`
	Type    string `json:"type"`
	Payload struct {
		Event struct {
			Type     string `json:"type"`
			Subtype  string `json:"subtype"`
			BotID    string `json:"bot_id"`
			User     string `json:"user"`
			Channel  string `json:"channel"`
			Text     string `json:"text"`
			TS       string `json:"ts"`
			ThreadTS string `json:"thread_ts"`
		} `json:"event"`
		Auths []struct {
			User string `json:"user_id"`
			Bot  bool   `json:"is_bot"`
		} `json:"authorizations"`
		Type    string                    `json:"type"`
		User    struct{ ID, Name string } `json:"user"`
		Channel struct{ ID string }       `json:"channel"`
		Message struct {
			TS       string `json:"ts"`
			ThreadTS string `json:"thread_ts"`
		} `json:"message"`
		Actions []struct {
			Type     string `json:"type"`
			Value    string `json:"value"`
			Selected []struct {
				Value string `json:"value"`
			} `json:"selected_options"`
		} `json:"actions"`
	} `json:"payload"`
}

// slackTag is a link Slack makes of "#smithy" when the workspace has a channel by that name.
var slackTag = lazyre.Lazy(`<#[CG][A-Z0-9]+\|smithy>`)

var slackNameRe = lazyre.Lazy(`<@[A-Z0-9]+(\|[^>]*)?>`)

func (s *Slack) inbound(e slackEnvelope) []Inbound {
	p := e.Payload
	switch e.Type {
	case "events_api":
		ev := p.Event
		if ev.Type != "message" || ev.Subtype != "" || ev.BotID != "" || ev.Text == "" || ev.Channel == "" || !heard(s.Channels, ev.Channel, ev.User) {
			return nil
		}
		in := Inbound{Channel: ev.Channel, Thread: ev.TS, Ref: ev.TS, By: ev.User, At: ev.TS,
			Text: text.Clip(slackUnesc(slackTag.ReplaceAllString(ev.Text, "#smithy")), 4000)}
		if ev.ThreadTS != "" {
			in.Thread = ev.ThreadTS
		}
		for _, a := range p.Auths {
			if m := "<@" + a.User + ">"; a.Bot && a.User != "" && strings.Contains(ev.Text, m) {
				in.Mention = m
			}
		}
		in.Others = slices.ContainsFunc(slackNameRe.FindAllStringSubmatch(ev.Text, -1), func(m []string) bool { return m[0] != in.Mention })
		return []Inbound{in}
	case "interactive":
		if p.Type == "block_actions" && len(p.Actions) == 1 && p.Actions[0].Type == "multi_static_select" && p.Channel.ID != "" && heard(s.Channels, p.Channel.ID, p.User.ID) {
			var picks []string
			for _, o := range p.Actions[0].Selected {
				if len(o.Value) > 64 || strings.Contains(o.Value, ",") {
					return nil
				}
				picks = append(picks, o.Value)
			}
			if len(picks) == 0 || len(picks) > 100 {
				return nil
			}
			return []Inbound{{Channel: p.Channel.ID, Picks: strings.Join(picks, ","), Ref: p.Message.TS, By: p.User.ID, Name: p.User.Name}}
		}
		if p.Type == "block_actions" && len(p.Actions) == 1 && len(p.Actions[0].Value) <= 64 && p.Channel.ID != "" && heard(s.Channels, p.Channel.ID, p.User.ID) {
			return []Inbound{{Channel: p.Channel.ID, Button: p.Actions[0].Value, Ref: p.Message.TS, Thread: p.Message.ThreadTS, By: p.User.ID, Name: p.User.Name}}
		}
	}
	return nil
}

// Receive waits up to the poll timeout for Socket Mode envelopes (connecting first if needed),
// acknowledges each one, and returns the thread replies and button presses that count.
func (s *Slack) Receive(ctx context.Context) ([]Inbound, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		if err := s.connect(ctx); err != nil {
			return nil, err
		}
	}
	timer := time.NewTimer(s.poll())
	defer timer.Stop()
	var out []Inbound
	for {
		select {
		case <-ctx.Done():
			s.drop()
			return out, nil
		case <-timer.C:
			return out, nil
		case err := <-s.errs:
			s.drop()
			if errors.Is(err, errWSClosed) {
				return out, nil
			}
			return out, fmt.Errorf("slack socket: %s", s.scrub(err.Error()))
		case m := <-s.msgs:
			var e slackEnvelope
			if json.Unmarshal(m, &e) != nil {
				continue
			}
			if e.ID != "" {
				ack, _ := json.Marshal(map[string]string{"envelope_id": e.ID})
				if err := s.ws.WriteText(ack); err != nil {
					s.drop()
					return out, fmt.Errorf("slack socket: %s", s.scrub(err.Error()))
				}
			}
			if e.Type == "disconnect" {
				s.drop()
				return out, nil
			}
			out = append(out, s.inbound(e)...)
			if len(out) > 0 {
				return out, nil
			}
		}
	}
}
