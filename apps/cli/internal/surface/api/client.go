package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/net/bridge"
	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
	livech "github.com/Zovaris/smithy/apps/cli/internal/surface/live"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// Client talks to a daemon's API. Token may be empty behind tailscale serve.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
	Retry time.Duration // first reconnect wait (default 1s), doubling to 30s
	// Socket is the daemon's Unix socket (daemon.socket), tried before Base's TCP address.
	Socket string
	// Header is added to every request (the bus key of a BusClient).
	Header map[string]string
}

// Client is an API client for this daemon: its Unix socket first when it has one, else TCP.
func (i Info) Client(token string) *Client {
	return &Client{Base: i.URL(), Token: token, Socket: i.Socket}
}

// ClientMsg is one thing Follow reports: an event, a (re)connect, or a lost stream.
type ClientMsg struct {
	Event     *store.Event
	Connected bool
	Err       error
	// Notices is set when the inbox changed: a new notice, or read marks or an answer moved.
	Notices bool
}

// DefaultTimeout bounds one request when Client.HTTP is unset; the live channel has no bound.
const DefaultTimeout = 5 * time.Minute

var boundedHTTP = &http.Client{Timeout: DefaultTimeout}

// HTTPClient is the client's HTTP client, one with DefaultTimeout when unset.
func (c *Client) HTTPClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	if t, ok := c.ssh(); ok {
		return bridge.HTTPClient(t, DefaultTimeout)
	}
	if c.Socket != "" {
		h, _ := viaSocket.LoadOrStore(c.Socket, &http.Client{Timeout: DefaultTimeout, Transport: &http.Transport{DialContext: socketDial(c.Socket)}})
		return h.(*http.Client)
	}
	return boundedHTTP
}

// viaSocket holds one HTTP client per Unix socket path, so connections are reused.
var viaSocket sync.Map

// socketDial opens the Unix socket at path when it answers, else addr over TCP.
func socketDial(path string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := &net.Dialer{Timeout: 15 * time.Second}
		if path != "" {
			if conn, err := d.DialContext(ctx, "unix", path); err == nil {
				return conn, nil
			}
		}
		return d.DialContext(ctx, network, addr)
	}
}

// ssh is the target when Base is ssh://user@host: requests go through `smithy bridge` there.
func (c *Client) ssh() (bridge.Target, bool) {
	if !bridge.Is(c.Base) {
		return bridge.Target{}, false
	}
	t, err := bridge.Parse(c.Base)
	return t, err == nil
}

// base is the URL requests are built on: an ssh server's daemon sees a loopback Host.
func (c *Client) base() string {
	if bridge.Is(c.Base) {
		return bridge.Base
	}
	return strings.TrimRight(c.Base, "/")
}

// NewRequest builds an authenticated request to path on the daemon.
func (c *Client) NewRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, method, c.base()+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		r.Header.Set("Authorization", "Bearer "+c.Token)
	}
	for k, v := range c.Header {
		r.Header.Set(k, v)
	}
	return r, nil
}

// State is GET /v1/state.
func (c *Client) State(ctx context.Context) (State, error) {
	var st State
	r, err := c.NewRequest(ctx, "GET", "/v1/state", nil)
	if err != nil {
		return st, err
	}
	res, err := c.HTTPClient().Do(r)
	if err != nil {
		return st, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return st, fmt.Errorf("daemon state: %s", res.Status)
	}
	return st, json.NewDecoder(res.Body).Decode(&st)
}

// Decide posts an answer; the outcome is the recorded one (Won only for the answer that won).
func (c *Client) Decide(ctx context.Context, id, answer string) (Outcome, error) {
	var o Outcome
	b, _ := json.Marshal(map[string]string{"id": id, "answer": answer})
	r, err := c.NewRequest(ctx, "POST", "/v1/decisions", b)
	if err != nil {
		return o, err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := c.HTTPClient().Do(r)
	if err != nil {
		return o, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 409 {
		return o, fmt.Errorf("daemon decisions: %s", res.Status)
	}
	return o, json.NewDecoder(res.Body).Decode(&o)
}

// Ask records a warden decision (decide:<batch>/<item>/<key>) on the daemon (POST /v1/asks).
func (c *Client) Ask(ctx context.Context, id, question string, options []string) error {
	return c.AskMulti(ctx, id, question, options, false)
}

// AskMulti is Ask for a question whose options may be picked together when multi is true.
func (c *Client) AskMulti(ctx context.Context, id, question string, options []string, multi bool) error {
	return c.AskIn(ctx, "", id, question, options, multi)
}

// AskIn is AskMulti for a question a daemon session asks: the question shows in that session.
func (c *Client) AskIn(ctx context.Context, session, id, question string, options []string, multi bool) error {
	return c.AskSpec(ctx, AskSpec{ID: id, Question: question, Options: options, Multi: multi, Session: session})
}

// AskSpec is POST /v1/asks' body: one question, its options and their optional previews.
type AskSpec struct {
	ID        string     `json:"id"`
	Question  string     `json:"question"`
	Options   []string   `json:"options,omitempty"`
	Previews  []string   `json:"previews,omitempty"`
	Topic     string     `json:"topic,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	Multi     bool       `json:"multi,omitempty"`
	Session   string     `json:"session,omitempty"`
}

// AskSpec records the question a on the daemon.
func (c *Client) AskSpec(ctx context.Context, a AskSpec) error {
	b, _ := json.Marshal(a)
	r, err := c.NewRequest(ctx, "POST", "/v1/asks", b)
	if err != nil {
		return err
	}
	res, err := c.HTTPClient().Do(r)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("daemon asks: %s", res.Status)
	}
	return nil
}

// Decision is GET /v1/decisions/{id}; Outcome is nil until someone answers.
func (c *Client) Decision(ctx context.Context, id string) (Decision, error) {
	return c.WaitDecision(ctx, id, 0)
}

// WaitDecision is Decision held by the daemon for up to wait until someone answers (a daemon
// from before ?wait= answers at once).
func (c *Client) WaitDecision(ctx context.Context, id string, wait time.Duration) (Decision, error) {
	var d Decision
	path := "/v1/decisions/" + url.PathEscape(id)
	if wait > 0 {
		path += "?wait=" + wait.String()
	}
	r, err := c.NewRequest(ctx, "GET", path, nil)
	if err != nil {
		return d, err
	}
	res, err := c.HTTPClient().Do(r)
	if err != nil {
		return d, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return d, fmt.Errorf("daemon decision: %s", res.Status)
	}
	return d, json.NewDecoder(res.Body).Decode(&d)
}

// Follow streams every event after since to out until ctx ends, reconnecting with backoff and
// resuming from the last seq it delivered, so a daemon restart neither drops nor repeats events.
func (c *Client) Follow(ctx context.Context, since int64, out chan<- ClientMsg) {
	wait := c.Retry
	if wait <= 0 {
		wait = time.Second
	}
	first := wait
	last := since
	for ctx.Err() == nil {
		got, err := c.live(ctx, &last, out)
		if ctx.Err() != nil {
			return
		}
		if got {
			wait = first
		}
		if err == nil {
			err = fmt.Errorf("daemon closed the stream")
		}
		select {
		case out <- ClientMsg{Err: err}:
		case <-ctx.Done():
			return
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
		wait = min(wait*2, 30*time.Second)
	}
}

// live reads the event log over one live channel connection (ADR 0018).
func (c *Client) live(ctx context.Context, last *int64, out chan<- ClientMsg) (connected bool, err error) {
	u, err := url.Parse(c.base() + "/v1/live")
	if err != nil {
		return false, err
	}
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	h := http.Header{}
	if c.Token != "" {
		h.Set("Authorization", "Bearer "+c.Token)
	}
	for k, v := range c.Header {
		h.Set(k, v)
	}
	dial := socketDial(c.Socket)
	if t, ok := c.ssh(); ok {
		dial = bridge.Dialer(t)
	}
	conn, err := wsframe.DialVia(ctx, u, h, dial)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	id := int64(1)
	sub, _ := json.Marshal(livech.SubscribeParams{Topics: []string{"events", "notices"}, Since: map[string]int64{"events": *last}})
	req, _ := json.Marshal(livech.Msg{ID: &id, Method: "subscribe", Params: sub})
	if err := conn.WriteText(req); err != nil {
		return false, err
	}
	subscribed := false
	for {
		b, err := conn.Read(time.Time{})
		if err != nil {
			return subscribed, err
		}
		var m livech.Msg
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if !subscribed && m.ID != nil && *m.ID == id {
			if m.Error != nil {
				return false, fmt.Errorf("subscribe: %s", m.Error.Message)
			}
			subscribed = true
			select {
			case out <- ClientMsg{Connected: true}:
			case <-ctx.Done():
				return true, nil
			}
			continue
		}
		if len(m.Data) == 0 {
			continue
		}
		if m.Topic == "notices" {
			select {
			case out <- ClientMsg{Notices: true}:
			case <-ctx.Done():
				return true, nil
			}
			continue
		}
		if m.Topic != "events" {
			continue
		}
		var evs []store.Event
		if m.Method == "batch" {
			_ = json.Unmarshal(m.Data, &evs)
		} else {
			var e store.Event
			if json.Unmarshal(m.Data, &e) == nil {
				evs = append(evs, e)
			}
		}
		for _, e := range evs {
			if e.Seq <= *last {
				continue
			}
			*last = e.Seq
			select {
			case out <- ClientMsg{Event: &e}:
			case <-ctx.Done():
				return true, nil
			}
		}
	}
}

// readRetry is the first wait before a GET goes again after the connection failed (the daemon
// restarting, a dropped keep-alive); the waits double up to readRetryMax, about 4s in all.
const (
	readRetry    = 125 * time.Millisecond
	readRetryMax = 2 * time.Second
)

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	var res *http.Response
	for wait := readRetry; ; wait *= 2 {
		r, err := c.NewRequest(ctx, method, path, b)
		if err != nil {
			return err
		}
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		res, err = c.HTTPClient().Do(r)
		if err == nil {
			break
		}
		if method != "GET" || wait > readRetryMax || ctx.Err() != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var e struct{ Error, Field string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 4<<10)).Decode(&e)
		if e.Field != "" {
			return &FieldError{Field: e.Field, Msg: e.Error}
		}
		if e.Error != "" {
			return fmt.Errorf("daemon %s: %s", path, e.Error)
		}
		if res.StatusCode == http.StatusNotFound {
			return fmt.Errorf("daemon %s: %w", path, ErrNotFound)
		}
		return fmt.Errorf("daemon %s: %s", path, res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// PairCode is POST /v1/pair/code: a one-use code another machine trades for a device token with
// scope ("rw" or "ro"; "" is rw).
func (c *Client) PairCode(ctx context.Context, scope string) (PairCode, error) {
	var p PairCode
	return p, c.call(ctx, "POST", "/v1/pair/code", map[string]string{"scope": scope}, &p)
}

// TailnetStart is what POST /v1/remote/tailnet starts the embedded tailnet node with. AuthKey
// is used once and never stored.
type TailnetStart struct {
	Name       string   `json:"name,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Ephemeral  bool     `json:"ephemeral,omitempty"`
	ControlURL string   `json:"control_url,omitempty"`
	AuthKey    string   `json:"auth_key,omitempty"`
}

// TailnetStatus is the embedded tailnet node's state: State is "off", "starting",
// "NeedsLogin" (open AuthURL), "Running" or "failed" (Error says why); Serving is true once
// HTTPS on DNSName answers.
type TailnetStatus struct {
	State   string `json:"state"`
	AuthURL string `json:"auth_url,omitempty"`
	DNSName string `json:"dns_name,omitempty"`
	Login   string `json:"login,omitempty"`
	Tagged  bool   `json:"tagged,omitempty"`
	Serving bool   `json:"serving,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Tailnet is GET, POST (start, with st) or DELETE (stop) /v1/remote/tailnet.
func (c *Client) Tailnet(ctx context.Context, method string, st *TailnetStart) (TailnetStatus, error) {
	var s TailnetStatus
	var body any
	if st != nil {
		body = st
	}
	return s, c.call(ctx, method, "/v1/remote/tailnet", body, &s)
}

// Tunnel is the daemon's Cloudflare quick tunnel (GET /v1/remote/cloudflare).
type Tunnel struct {
	On      bool      `json:"on"`
	URL     string    `json:"url,omitempty"`
	Started time.Time `json:"started,omitzero"`
}

// Cloudflare is /v1/remote/cloudflare: GET reads the tunnel, POST starts it (running bin, or the
// cloudflared the daemon finds when bin is empty), DELETE stops it.
func (c *Client) Cloudflare(ctx context.Context, method, bin string) (Tunnel, error) {
	var t Tunnel
	var body any
	if method == "POST" {
		body = map[string]string{"bin": bin}
	}
	return t, c.call(ctx, method, "/v1/remote/cloudflare", body, &t)
}

// PairCode is a pairing code, when it stops working and the scope its device gets.
type PairCode struct {
	Code    string    `json:"code"`
	Expires time.Time `json:"expires"`
	Scope   string    `json:"scope"`
	Join    string    `json:"join,omitempty"`
}

// Device is a device paired with the daemon: its scope and when and where it was last seen.
type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Scope    string    `json:"scope"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen,omitzero"`
	LastAddr string    `json:"last_addr,omitempty"`
}

// Devices is GET /v1/devices (the daemon token only).
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var ds []Device
	return ds, c.call(ctx, "GET", "/v1/devices", nil, &ds)
}

// Notice is one inbox entry (GET /v1/notices); Read is the caller's own mark.
type Notice struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	Kind     string    `json:"kind"`
	Server   string    `json:"server,omitempty"`
	Session  string    `json:"session,omitempty"`
	Title    string    `json:"title"`
	Text     string    `json:"text,omitempty"`
	URL      string    `json:"url,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Answered string    `json:"answered,omitempty"`
	Read     bool      `json:"read,omitempty"`
}

// NoticeList is the inbox, newest first, and how many the caller has not read.
type NoticeList struct {
	Notices []Notice `json:"notices"`
	Unread  int      `json:"unread"`
}

// Notices is GET /v1/notices.
func (c *Client) Notices(ctx context.Context) (NoticeList, error) {
	var l NoticeList
	return l, c.call(ctx, "GET", "/v1/notices", nil, &l)
}

// ReadNotices is POST /v1/notices/read: marks ids read for this caller (none: all); it returns
// how many stay unread.
func (c *Client) ReadNotices(ctx context.Context, ids []int64) (int, error) {
	var r struct {
		Unread int `json:"unread"`
	}
	err := c.call(ctx, "POST", "/v1/notices/read", map[string][]int64{"ids": ids}, &r)
	return r.Unread, err
}

// RevokeDevice is DELETE /v1/devices/{id}: the device's token stops working at once.
func (c *Client) RevokeDevice(ctx context.Context, id string) error {
	return c.call(ctx, "DELETE", "/v1/devices/"+url.PathEscape(id), nil, nil)
}

// StartSession is POST /v1/sessions: agent "" is the last used one; msg may be empty.
func (c *Client) StartSession(ctx context.Context, agent, dir, msg string) (Session, error) {
	var s Session
	err := c.call(ctx, "POST", "/v1/sessions", map[string]string{"agent": agent, "dir": dir, "message": msg}, &s)
	return s, err
}

// StartBot is POST /v1/sessions for a conversation with a bot; msg is its first message.
func (c *Client) StartBot(ctx context.Context, bot, dir, msg string) (Session, error) {
	var s Session
	err := c.call(ctx, "POST", "/v1/sessions", map[string]string{"bot": bot, "dir": dir, "message": msg}, &s)
	return s, err
}

// SendSession is POST /v1/sessions/{id}/messages.
func (c *Client) SendSession(ctx context.Context, id, text string) error {
	return c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/messages", map[string]string{"text": text}, nil)
}

// SaveImage is POST /v1/sessions/{id}/images, or POST /v1/images before a session exists: the
// daemon keeps a pasted image and answers the path every client shows and the agent reads.
func (c *Client) SaveImage(ctx context.Context, session string, data []byte) (string, error) {
	path := "/v1/images"
	if session != "" {
		path = "/v1/sessions/" + url.PathEscape(session) + "/images"
	}
	var out struct{ Path string }
	err := c.call(ctx, "POST", path, map[string][]byte{"data": data}, &out)
	return out.Path, err
}

// Shell is POST /v1/sessions/{id}/shell: cmd runs in the session folder and lands in its
// transcript as a session_shell event. With bg, or once it runs past shell.background_after, the
// answer has Running set and its job's ID: the event with that ID brings the run.
func (c *Client) Shell(ctx context.Context, id, cmd string, bg bool) (ShellRun, error) {
	var r ShellRun
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/shell", map[string]any{"cmd": cmd, "background": bg}, &r)
	return r, err
}

// Jobs is GET /v1/jobs: the background tasks, newest first, without their output.
func (c *Client) Jobs(ctx context.Context) ([]Job, error) {
	var js []Job
	err := c.call(ctx, "GET", "/v1/jobs", nil, &js)
	return js, err
}

// Job is GET /v1/jobs/{id}: one background task with its output.
func (c *Client) Job(ctx context.Context, id string) (Job, error) {
	var j Job
	err := c.call(ctx, "GET", "/v1/jobs/"+url.PathEscape(id), nil, &j)
	return j, err
}

// StopJob is POST /v1/jobs/{id}/stop.
func (c *Client) StopJob(ctx context.Context, id string) error {
	return c.call(ctx, "POST", "/v1/jobs/"+url.PathEscape(id)+"/stop", map[string]string{}, nil)
}

// StopSession is POST /v1/sessions/{id}/stop.
func (c *Client) StopSession(ctx context.Context, id string) error {
	return c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/stop", map[string]string{}, nil)
}

func (c *Client) CompactSession(ctx context.Context, id string) error {
	return c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/compact", nil, nil)
}

// ForkSession is POST /v1/sessions/{id}/fork: a new session with the conversation up to message
// at (its event seq; 0 for the last), linked to its parent.
func (c *Client) ForkSession(ctx context.Context, id string, at int64) (Session, error) {
	var s Session
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/fork", map[string]int64{"at": at}, &s)
	return s, err
}

// CutSession is POST /v1/sessions/{id}/cut: a new session that continues from the session's
// compact summary and the messages after it, linked both ways; the old session keeps its history.
func (c *Client) CutSession(ctx context.Context, id string) (Session, error) {
	var s Session
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/cut", map[string]any{}, &s)
	return s, err
}

// Btw is POST /v1/sessions/{id}/btw waiting for the answer: a side question about the session,
// after the side thread's earlier turns, that never enters its transcript or context.
func (c *Client) Btw(ctx context.Context, id, question string, thread []BtwTurn) (BtwAnswer, error) {
	var a BtwAnswer
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/btw", map[string]any{"question": question, "wait": true, "thread": thread}, &a)
	return a, err
}

// Handoff is POST /v1/sessions/{id}/handoff: write the session's handoff file (to path, else
// .smithy/handoffs/) and, with to (<harness>[:<model>] or api:<provider>/<model>), start a session
// there from it.
func (c *Client) Handoff(ctx context.Context, id, to, path string) (Handoff, error) {
	var h Handoff
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/handoff", map[string]string{"to": to, "path": path}, &h)
	return h, err
}

// ImportableSessions is GET /v1/migrate/sessions: the newest sessions of Claude Code, Codex and
// OpenCode on the daemon's machine.
func (c *Client) ImportableSessions(ctx context.Context, limit int) ([]ImportableSession, error) {
	var r struct {
		Sessions []ImportableSession `json:"sessions"`
	}
	err := c.call(ctx, "GET", "/v1/migrate/sessions?limit="+strconv.Itoa(limit), nil, &r)
	return r.Sessions, err
}

// ImportSession is POST /v1/migrate/import: start a session from another harness's session (its
// id or transcript path ref) with a summary of it; dir and to (<harness>[:<model>]) are optional.
func (c *Client) ImportSession(ctx context.Context, harness, ref, dir, to string) (ImportedSession, error) {
	var s ImportedSession
	err := c.call(ctx, "POST", "/v1/migrate/import", map[string]string{"harness": harness, "ref": ref, "dir": dir, "to": to}, &s)
	return s, err
}

// SetSessionModel is PUT /v1/sessions/{id}/model: the model and effort its next turns run with.
func (c *Client) SetSessionModel(ctx context.Context, id, model, effort string) (Session, error) {
	var s Session
	err := c.call(ctx, "PUT", "/v1/sessions/"+url.PathEscape(id)+"/model", map[string]string{"model": model, "effort": effort}, &s)
	return s, err
}

// SetSessionGoal is PUT /v1/sessions/{id}/goal: the goal the daemon continues it toward ("" clears).
func (c *Client) SetSessionGoal(ctx context.Context, id, goal string) (Session, error) {
	var s Session
	err := c.call(ctx, "PUT", "/v1/sessions/"+url.PathEscape(id)+"/goal", map[string]string{"goal": goal}, &s)
	return s, err
}

// SetSessionArchived is PUT /v1/sessions/{id}/archive: archived hides it from session lists.
func (c *Client) SetSessionArchived(ctx context.Context, id string, archived bool) (Session, error) {
	var s Session
	err := c.call(ctx, "PUT", "/v1/sessions/"+url.PathEscape(id)+"/archive", map[string]bool{"archived": archived}, &s)
	return s, err
}

// Sessions is GET /v1/sessions.
func (c *Client) Sessions(ctx context.Context) (SessionList, error) {
	var l SessionList
	err := c.call(ctx, "GET", "/v1/sessions", nil, &l)
	return l, err
}

// Session is GET /v1/sessions/{id}.
func (c *Client) Session(ctx context.Context, id string) (Session, error) {
	var s Session
	err := c.call(ctx, "GET", "/v1/sessions/"+url.PathEscape(id), nil, &s)
	return s, err
}

// SessionPage is GET /v1/sessions?limit=&cursor=&status=&agent=&project=&q=: one page, newest
// first; status "archived" lists the archived ones.
func (c *Client) SessionPage(ctx context.Context, q url.Values) (SessionList, error) {
	var l SessionList
	err := c.call(ctx, "GET", "/v1/sessions?"+q.Encode(), nil, &l)
	return l, err
}

// Setup is GET /v1/setup: detected agents, the default agent/model, the kit and skills/MCP.
func (c *Client) Setup(ctx context.Context) (Setup, error) {
	var s Setup
	err := c.call(ctx, "GET", "/v1/setup", nil, &s)
	return s, err
}

// Models is GET /v1/agents/{agent}/models: the models agent reports; refresh skips the day's cache.
func (c *Client) Models(ctx context.Context, agent string, refresh bool) (models.List, error) {
	var l models.List
	p := "/v1/agents/" + url.PathEscape(agent) + "/models"
	if refresh {
		p += "?refresh=1"
	}
	err := c.call(ctx, "GET", p, nil, &l)
	return l, err
}

// SetDefault is PUT /v1/setup/default: the agent and model new sessions start with.
func (c *Client) SetDefault(ctx context.Context, agent, model string) error {
	return c.call(ctx, "PUT", "/v1/setup/default", AgentChoice{Agent: agent, Model: model}, nil)
}

// SetKit is PUT /v1/setup/kit: what goes into every driven CLI.
func (c *Client) SetKit(ctx context.Context, k KitChoice) error {
	if k.Skills == nil {
		k.Skills = []string{}
	}
	return c.call(ctx, "PUT", "/v1/setup/kit", k, nil)
}

// InstallSkills is POST /v1/setup/skills/install; harness "" is every detected one.
func (c *Client) InstallSkills(ctx context.Context, harness string) (string, error) {
	var out struct{ Output string }
	err := c.call(ctx, "POST", "/v1/setup/skills/install", map[string]string{"harness": harness}, &out)
	return out.Output, err
}

// AgentInstall is the result of installing one agent CLI: Found says whether the daemon's PATH now
// has it.
type AgentInstall struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
	Found  bool   `json:"found"`
}

// InstallAgent is POST /v1/setup/agents/install: runs the catalog's install command for agent.
func (c *Client) InstallAgent(ctx context.Context, agent string) (AgentInstall, error) {
	var out AgentInstall
	err := c.call(ctx, "POST", "/v1/setup/agents/install", map[string]string{"agent": agent}, &out)
	return out, err
}

// Projects is GET /v1/projects: the folders new sessions can start in, and the default.
func (c *Client) Projects(ctx context.Context) (ProjectList, error) {
	var l ProjectList
	err := c.call(ctx, "GET", "/v1/projects", nil, &l)
	return l, err
}

// AddProject is POST /v1/projects; def also makes dir the default.
func (c *Client) AddProject(ctx context.Context, dir string, def bool) (ProjectList, error) {
	var l ProjectList
	err := c.call(ctx, "POST", "/v1/projects", map[string]any{"dir": dir, "default": def}, &l)
	return l, err
}

// RegisterFolder is POST /v1/folders: a client on the daemon's machine names the folder it runs
// in, so the views can read it before a session starts. The daemon refuses remote clients.
func (c *Client) RegisterFolder(ctx context.Context, dir string) error {
	return c.call(ctx, "POST", "/v1/folders", map[string]string{"dir": dir}, nil)
}

// RemoveProject is DELETE /v1/projects.
func (c *Client) RemoveProject(ctx context.Context, dir string) (ProjectList, error) {
	var l ProjectList
	err := c.call(ctx, "DELETE", "/v1/projects", map[string]string{"dir": dir}, &l)
	return l, err
}

// Tasks is GET /v1/tasks: the task lists of the project at dir ("" is the default project).
func (c *Client) Tasks(ctx context.Context, dir string) (TaskBoard, error) {
	var b TaskBoard
	p := "/v1/tasks?project=" + url.QueryEscape(dir)
	if dir == AllProjects {
		p = "/v1/tasks?all=1"
	}
	err := c.call(ctx, "GET", p, nil, &b)
	return b, err
}

// MoveTask is PUT /v1/tasks/status: it writes status to the task file's Status line.
func (c *Client) MoveTask(ctx context.Context, file, status string) (TaskCard, error) {
	var t TaskCard
	err := c.call(ctx, "PUT", "/v1/tasks/status", map[string]string{"file": file, "status": status}, &t)
	return t, err
}

// ListDirs is GET /v1/fs: the folders inside dir on the daemon's machine ("" is its home).
func (c *Client) ListDirs(ctx context.Context, dir string) (DirList, error) {
	var l DirList
	err := c.call(ctx, "GET", "/v1/fs?dir="+url.QueryEscape(dir), nil, &l)
	return l, err
}

// Settings is GET /v1/settings: every setting, the stored API keys (masked) and serve mode.
func (c *Client) Settings(ctx context.Context) (Settings, error) {
	var s Settings
	err := c.call(ctx, "GET", "/v1/settings", nil, &s)
	return s, err
}

// Channels is GET /v1/connect/channels: the chat channels and what each does.
func (c *Client) Channels(ctx context.Context) (ChannelList, error) {
	var l ChannelList
	err := c.call(ctx, "GET", "/v1/connect/channels", nil, &l)
	return l, err
}

// SaveChannel is POST /v1/connect/channels: adds a channel or saves an edited one. A *FieldError names
// the field that is wrong.
func (c *Client) SaveChannel(ctx context.Context, e ChannelEdit) (ChannelsSaved, error) {
	var s ChannelsSaved
	err := c.call(ctx, "POST", "/v1/connect/channels", e, &s)
	return s, err
}

// RemoveChannel is DELETE /v1/connect/channels.
func (c *Client) RemoveChannel(ctx context.Context, e ChannelEdit) (ChannelsSaved, error) {
	var s ChannelsSaved
	err := c.call(ctx, "DELETE", "/v1/connect/channels", e, &s)
	return s, err
}

// SaveBot is PUT /v1/connect/bots/{app}/{bot}: stores the bot's tokens in the daemon's key store.
func (c *Client) SaveBot(ctx context.Context, app, bot string, t BotTokens) (ChannelsSaved, error) {
	var s ChannelsSaved
	err := c.call(ctx, "PUT", "/v1/connect/bots/"+url.PathEscape(app)+"/"+url.PathEscape(bot), t, &s)
	return s, err
}

// RemoveBot is DELETE /v1/connect/bots/{app}/{bot}: forgets a bot no channel uses.
func (c *Client) RemoveBot(ctx context.Context, app, bot string) (ChannelsSaved, error) {
	var s ChannelsSaved
	err := c.call(ctx, "DELETE", "/v1/connect/bots/"+url.PathEscape(app)+"/"+url.PathEscape(bot), nil, &s)
	return s, err
}

// ConnectTest is POST /v1/connect/test: a test message on every chat channel, or on the one
// channel names (its name or key).
func (c *Client) ConnectTest(ctx context.Context, channel string) (ConnectTestResult, error) {
	var r ConnectTestResult
	err := c.call(ctx, "POST", "/v1/connect/test", map[string]string{"channel": channel}, &r)
	return r, err
}

// TestProvider is POST /v1/providers/{name}/test: lists the provider's models, spending no tokens.
func (c *Client) TestProvider(ctx context.Context, name string) (ProviderTestResult, error) {
	var r ProviderTestResult
	err := c.call(ctx, "POST", "/v1/providers/"+url.PathEscape(name)+"/test", map[string]string{}, &r)
	return r, err
}

// SetSetting is PUT /v1/settings/{key}: saves key in the user's file.
func (c *Client) SetSetting(ctx context.Context, key, value string) error {
	return c.call(ctx, "PUT", "/v1/settings/"+url.PathEscape(key), map[string]string{"value": value}, nil)
}

// UnsetSetting is DELETE /v1/settings/{key}: back to its default.
func (c *Client) UnsetSetting(ctx context.Context, key string) error {
	return c.call(ctx, "DELETE", "/v1/settings/"+url.PathEscape(key), map[string]string{}, nil)
}

// SetKey is PUT /v1/keys/{service}: stores service's API key in the auth file.
func (c *Client) SetKey(ctx context.Context, service, key string) error {
	return c.call(ctx, "PUT", "/v1/keys/"+url.PathEscape(service), map[string]string{"key": key}, nil)
}

// RemoveKey is DELETE /v1/keys/{service}.
func (c *Client) RemoveKey(ctx context.Context, service string) error {
	return c.call(ctx, "DELETE", "/v1/keys/"+url.PathEscape(service), map[string]string{}, nil)
}

// SetServe is PUT /v1/serve: off pauses serve (auto.paused true), on resumes it.
func (c *Client) SetServe(ctx context.Context, on bool) error {
	return c.call(ctx, "PUT", "/v1/serve", map[string]bool{"on": on}, nil)
}

// Doctor is GET /v1/doctor: smithy doctor's lines.
func (c *Client) Doctor(ctx context.Context) ([]string, error) {
	var out struct{ Lines []string }
	err := c.call(ctx, "GET", "/v1/doctor", nil, &out)
	return out.Lines, err
}

// SessionLinks is GET /v1/sessions/{id}/links.
func (c *Client) SessionLinks(ctx context.Context, id string) (SessionLinks, error) {
	var l SessionLinks
	err := c.call(ctx, "GET", "/v1/sessions/"+url.PathEscape(id)+"/links", nil, &l)
	return l, err
}

// AddLink is POST /v1/sessions/{id}/links: ref is a Linear id, #<n> or an http(s) URL.
func (c *Client) AddLink(ctx context.Context, id, ref string) (SessionLinks, error) {
	var l SessionLinks
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(id)+"/links", map[string]string{"ref": ref}, &l)
	return l, err
}

// RemoveLink is DELETE /v1/sessions/{id}/links?ref=…: ref is a linked URL or issue id.
func (c *Client) RemoveLink(ctx context.Context, id, ref string) (SessionLinks, error) {
	var l SessionLinks
	err := c.call(ctx, "DELETE", "/v1/sessions/"+url.PathEscape(id)+"/links?ref="+url.QueryEscape(ref), nil, &l)
	return l, err
}

// Workflows is GET /v1/workflows.
func (c *Client) Workflows(ctx context.Context) (WorkflowList, error) {
	var l WorkflowList
	err := c.call(ctx, "GET", scoped(ctx, "/v1/workflows"), nil, &l)
	return l, err
}

// Workflow is GET /v1/workflows/{name}: the file, its source and newest runs.
func (c *Client) Workflow(ctx context.Context, name string) (WorkflowDetail, error) {
	var d WorkflowDetail
	err := c.call(ctx, "GET", "/v1/workflows/"+url.PathEscape(name), nil, &d)
	return d, err
}

// RunWorkflow is POST /v1/workflows/{name}/run; via names the client (tui, cli).
func (c *Client) RunWorkflow(ctx context.Context, name, via string, inputs map[string]string) error {
	return c.call(ctx, "POST", "/v1/workflows/"+url.PathEscape(name)+"/run?via="+url.QueryEscape(via), map[string]any{"inputs": inputs}, nil)
}

// Schedules is GET /v1/schedules.
func (c *Client) Schedules(ctx context.Context) (ScheduleList, error) {
	var l ScheduleList
	err := c.call(ctx, "GET", scoped(ctx, "/v1/schedules"), nil, &l)
	return l, err
}

// Schedule is GET /v1/schedules/{name}.
func (c *Client) Schedule(ctx context.Context, name string) (ScheduleDetail, error) {
	var d ScheduleDetail
	err := c.call(ctx, "GET", "/v1/schedules/"+url.PathEscape(name), nil, &d)
	return d, err
}

// SetSchedule is POST /v1/schedules/{name}/enable or /disable.
func (c *Client) SetSchedule(ctx context.Context, name string, on bool) (workflow.SchedInfo, error) {
	op := "disable"
	if on {
		op = "enable"
	}
	var in workflow.SchedInfo
	err := c.call(ctx, "POST", "/v1/schedules/"+url.PathEscape(name)+"/"+op, map[string]string{}, &in)
	return in, err
}

// Scheduled is GET /v1/cron: the scheduled tasks and the template gallery.
func (c *Client) Cron(ctx context.Context) (CronList, error) {
	var l CronList
	err := c.call(ctx, "GET", scoped(ctx, "/v1/cron"), nil, &l)
	return l, err
}

// Bots is GET /v1/bots.
func (c *Client) Bots(ctx context.Context) (BotList, error) {
	var l BotList
	err := c.call(ctx, "GET", "/v1/bots", nil, &l)
	return l, err
}

// SaveCron is PUT /v1/cron/{name}: a new or changed task.
func (c *Client) SaveCron(ctx context.Context, sc workflow.Schedule) (workflow.SchedInfo, error) {
	var in workflow.SchedInfo
	err := c.call(ctx, "PUT", "/v1/cron/"+url.PathEscape(sc.Name), sc, &in)
	return in, err
}

// AddExamples is POST /v1/workflows/examples: the shipped examples that were not there yet.
func (c *Client) AddExamples(ctx context.Context) ([]string, error) {
	var out struct {
		Added []string `json:"added"`
	}
	err := c.call(ctx, "POST", "/v1/workflows/examples", map[string]string{}, &out)
	return out.Added, err
}

// RunCron is POST /v1/cron/{name}/run: the task runs now.
func (c *Client) RunCron(ctx context.Context, name string) error {
	return c.call(ctx, "POST", "/v1/cron/"+url.PathEscape(name)+"/run", map[string]string{}, nil)
}

// Run is POST /v1/run: a workflow, a template or a one-off prompt now.
func (c *Client) Run(ctx context.Context, req RunRequest) (RunStarted, error) {
	var out RunStarted
	err := c.call(ctx, "POST", "/v1/run", req, &out)
	return out, err
}

// RemoveSchedule is DELETE /v1/schedules/{name} (a task's workflow goes with it).
func (c *Client) RemoveSchedule(ctx context.Context, name string) error {
	return c.call(ctx, "DELETE", "/v1/schedules/"+url.PathEscape(name), nil, nil)
}

// BusClient speaks on the session bus for the session whose key it holds.
type BusClient struct {
	C   *Client
	Key string
}

func (b *BusClient) call(ctx context.Context, method, path string, body, out any) error {
	c := *b.C
	c.Header = map[string]string{BusKeyHeader: b.Key}
	return c.call(ctx, method, path, body, out)
}

// Send is POST /v1/bus/send: text to session to ("parent" for the parent).
func (b *BusClient) Send(ctx context.Context, to, text string) (Mail, error) {
	var m Mail
	err := b.call(ctx, "POST", "/v1/bus/send", map[string]string{"to": to, "text": text}, &m)
	return m, err
}

// Inbox is GET /v1/bus/inbox: the messages received after N since.
func (b *BusClient) Inbox(ctx context.Context, since int64) ([]Mail, error) {
	var ms []Mail
	err := b.call(ctx, "GET", "/v1/bus/inbox?since="+strconv.FormatInt(since, 10), nil, &ms)
	return ms, err
}

// Start is POST /v1/bus/start: a child session in this session's project.
func (b *BusClient) Start(ctx context.Context, req BusStartReq) (Session, error) {
	var s Session
	err := b.call(ctx, "POST", "/v1/bus/start", req, &s)
	return s, err
}

// tool runs a chat session's tool. The answer is what to tell the person there.
func (b *BusClient) tool(ctx context.Context, name string, req any) (string, error) {
	var out struct{ Text string }
	err := b.call(ctx, "POST", "/v1/bus/"+name, req, &out)
	return out.Text, err
}

// Model is POST /v1/bus/model: the model a person named in this session's chat.
func (b *BusClient) Model(ctx context.Context, req ModelReq) (string, error) {
	return b.tool(ctx, "model", req)
}

// UseApps is POST /v1/bus/apps: a search in the user's connected apps, or one of their tools.
func (b *BusClient) UseApps(ctx context.Context, req AppsReq) (string, error) {
	return b.tool(ctx, "apps", req)
}

// Merge is POST /v1/bus/merge: merges a pull request, or asks the person of this session's chat.
func (b *BusClient) Merge(ctx context.Context, req MergeReq) (string, error) {
	return b.tool(ctx, "merge", req)
}

// Issue is POST /v1/bus/issue: files an issue in the project's tracker.
func (b *BusClient) Issue(ctx context.Context, req IssueReq) (string, error) {
	return b.tool(ctx, "issue", req)
}

// Routine is POST /v1/bus/routine: the routines of the session's chat channel.
func (b *BusClient) Routine(ctx context.Context, req RoutineReq) (string, error) {
	return b.tool(ctx, "routine", req)
}

// Wake is POST /v1/bus/wake: when the session comes back to its conversation by itself.
func (b *BusClient) Wake(ctx context.Context, req WakeReq) (string, error) {
	return b.tool(ctx, "wake", req)
}

// Bot is POST /v1/bus/bot: lists the bots, or asks the person of this session's chat for a new one.
func (b *BusClient) Bot(ctx context.Context, req BotReq) (string, error) {
	return b.tool(ctx, "bot", req)
}

// Person is POST /v1/bus/person: what the person of this turn says about themselves.
func (b *BusClient) Person(ctx context.Context, req PersonReq) (string, error) {
	return b.tool(ctx, "person", req)
}

// TaskRun is POST /v1/bus/task: a background task for this session.
func (b *BusClient) TaskRun(ctx context.Context, req TaskRunReq) (TaskRunView, error) {
	var v TaskRunView
	err := b.call(ctx, "POST", "/v1/bus/task", req, &v)
	return v, err
}

// TaskOutput is GET /v1/bus/task/{id}: a task's full output.
func (b *BusClient) TaskOutput(ctx context.Context, id string) (TaskOutput, error) {
	var o TaskOutput
	err := b.call(ctx, "GET", "/v1/bus/task/"+url.PathEscape(id), nil, &o)
	return o, err
}

// RunSuggestion is POST /v1/sessions/{id}/suggestion: run a command the agent proposed.
func (c *Client) RunSuggestion(ctx context.Context, session, command string) (TaskRunView, error) {
	var v TaskRunView
	err := c.call(ctx, "POST", "/v1/sessions/"+url.PathEscape(session)+"/suggestion", map[string]string{"command": command}, &v)
	return v, err
}

// Mail is GET /v1/sessions/{id}/mail.
func (c *Client) Mail(ctx context.Context, id string) ([]Mail, error) {
	var ms []Mail
	err := c.call(ctx, "GET", "/v1/sessions/"+url.PathEscape(id)+"/mail", nil, &ms)
	return ms, err
}

// Tend is GET /v1/tend: the PRs the daemon tends and what it is doing on each.
func (c *Client) Tend(ctx context.Context) (TendList, error) {
	var out TendList
	err := c.call(ctx, "GET", "/v1/tend", nil, &out)
	return out, err
}

// ErrNotFound is a route the daemon does not have: an older daemon.
var ErrNotFound = errors.New("404 Not Found")

// Usage is GET /v1/usage: the token report for session ("" for none).
func (c *Client) Usage(ctx context.Context, session string) (events.Report, error) {
	var out events.Report
	err := c.call(ctx, "GET", scoped(ctx, zoned("/v1/usage?session="+url.QueryEscape(session))), nil, &out)
	return out, err
}

// Budget is GET /v1/usage/budget: today's reported spend and the daily cap.
func (c *Client) Budget(ctx context.Context) (events.Budget, error) {
	var out events.Budget
	err := c.call(ctx, "GET", "/v1/usage/budget", nil, &out)
	return out, err
}

// Stats is GET /v1/stats: the forge's views (agents, incoming, decisions, activity…) as tables, with
// what they count over p.
func (c *Client) Stats(ctx context.Context, p stats.Period) (stats.Report, error) {
	var out stats.Report
	err := c.call(ctx, "GET", scoped(ctx, zoned("/v1/stats?period="+url.QueryEscape(string(p)))), nil, &out)
	return out, err
}

// Plans is GET /v1/plans: every plan in the plans folder, the most recently changed first.
func (c *Client) Plans(ctx context.Context) (PlanList, error) {
	var out PlanList
	err := c.call(ctx, "GET", scoped(ctx, "/v1/plans"), nil, &out)
	return out, err
}

// Plan is GET /v1/plans/{repo}/{plan}: one plan's spec and tasks.
func (c *Client) Plan(ctx context.Context, repo, plan string) (Plan, error) {
	var out Plan
	err := c.call(ctx, "GET", "/v1/plans/"+url.PathEscape(repo)+"/"+url.PathEscape(plan), nil, &out)
	return out, err
}

// PlanFile is GET /v1/plans/{repo}/{plan}/{file}: the text of a plan's spec.md or a task file.
func (c *Client) PlanFile(ctx context.Context, repo, plan, file string) (PlanFile, error) {
	var out PlanFile
	err := c.call(ctx, "GET", "/v1/plans/"+url.PathEscape(repo)+"/"+url.PathEscape(plan)+"/"+url.PathEscape(file), nil, &out)
	return out, err
}

// Life is GET /v1/usage/life: lifetime totals, streaks and the day-by-day series.
func (c *Client) Life(ctx context.Context) (events.LifeReport, error) {
	var out events.LifeReport
	err := c.call(ctx, "GET", "/v1/usage/life", nil, &out)
	return out, err
}

// Context is GET /v1/sessions/{id}/context: the latest known prompt use and estimate.
func (c *Client) Context(ctx context.Context, session string) (usage.ContextReport, error) {
	var out usage.ContextReport
	err := c.call(ctx, "GET", "/v1/sessions/"+url.PathEscape(session)+"/context", nil, &out)
	return out, err
}

// BusKeyHeader carries a session's bus key on its requests.
const BusKeyHeader = "X-Smithy-Session-Key"
