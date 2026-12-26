// Package composio is a small client of Composio (docs.composio.dev): the apps a user can connect, the
// accounts they connected, and running an app's tools inside a session that is limited to the apps it was
// made for. The key of a project talks to the REST API v3.1 (Client), a personal one to the MCP server
// Composio has for those (Personal). Standard library only. The key goes in one header and in no error,
// URL or log.
package composio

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
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Base is Composio's API.
const Base = "https://backend.composio.dev/api/v3.1"

// User is the one user smithy names to Composio: the project behind the key is the person's own, so
// the name tells nobody apart and says nothing about who they are.
const User = "smithy"

// maxBody caps one reply, maxPages how many pages of accounts are read.
const (
	maxBody  = 8 << 20
	maxPages = 20
)

// API is what smithy asks of Composio, the same with either kind of key.
type API interface {
	Toolkits(ctx context.Context, q, cursor string, limit int) (Page, error)
	Toolkit(ctx context.Context, slug string) (Toolkit, error)
	Accounts(ctx context.Context) ([]Account, error)
	Account(ctx context.Context, app, id string) (Account, error)
	Disconnect(ctx context.Context, a Account) error
	Session(ctx context.Context, toolkits []string) (string, error)
	Link(ctx context.Context, session, toolkit string) (page, account string, err error)
	Search(ctx context.Context, session, work string) ([]Found, error)
	Tool(ctx context.Context, slug string) (Tool, error)
	Execute(ctx context.Context, session string, t Tool, args map[string]any) (json.RawMessage, error)
}

// New is the client that fits key. base, when set, replaces Composio's addresses (tests); cat keeps the
// list of apps between calls.
func New(key, base string, cat *Catalog) API {
	if IsPersonal(key) {
		return &Personal{Key: key, Base: base, Catalog: cat}
	}
	return &Client{Key: key, Base: base}
}

// IsPersonal reports whether key is one of a person ("For You") and not of a project.
func IsPersonal(key string) bool { return strings.HasPrefix(key, "ck_") }

// Client calls Composio's REST API with the key of a project. The zero HTTP and Base are the real ones.
type Client struct {
	Key  string
	Base string
	HTTP *http.Client
}

// Error is what went wrong, in words for a person. Status is 0 when Composio was not reached.
type Error struct {
	Status int
	After  time.Duration // on a 429, how long to wait; 0 when it did not say
	msg    string
}

func (e *Error) Error() string { return e.msg }

// ErrNoKey is a call without a key.
var ErrNoKey = &Error{Status: http.StatusUnauthorized, msg: "Composio has no key yet. Add one in Apps."}

// Status is the HTTP status behind err; 0 when there was none.
func Status(err error) int {
	if e := (*Error)(nil); errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// Toolkit is an app. Managed are the ways to sign in that need nothing but the person: without one,
// and without a key to paste, the app needs a developer's own OAuth app first.
type Toolkit struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	NoAuth  bool     `json:"no_auth"`
	Schemes []string `json:"auth_schemes"`
	Managed []string `json:"composio_managed_auth_schemes"`
	Meta    struct {
		Description string  `json:"description"`
		Tools       float64 `json:"tools_count"`
	} `json:"meta"`
}

// NeedsSetup reports whether a person first has to make a sign-in for the app in Composio. Only one with
// the app's own page needs an app registered there; a key is pasted on the link.
func (t Toolkit) NeedsSetup() bool {
	return !t.NoAuth && len(t.Managed) == 0 && len(t.Schemes) > 0 && !slices.ContainsFunc(t.Schemes, func(s string) bool { return !strings.HasPrefix(s, "OAUTH") })
}

// Account is one connection of an app. Only these fields are read: the reply also holds the state of
// the sign-in, which can carry its tokens.
type Account struct {
	ID      string `json:"id"`
	Toolkit struct {
		Slug string `json:"slug"`
	} `json:"toolkit"`
	Status  string `json:"status"`
	Reason  string `json:"status_reason"`
	Created string `json:"created_at"`
}

// Active reports whether the account can be used.
func (a Account) Active() bool { return a.Status == "ACTIVE" }

// Pending reports whether a person still has to finish the sign-in.
func (a Account) Pending() bool { return a.Status == "INITIATED" || a.Status == "INITIALIZING" }

// Tool is one action of an app and its hints. With a personal key Composio gives none.
type Tool struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
	Toolkit struct {
		Slug string `json:"slug"`
	} `json:"toolkit"`
	Input json.RawMessage `json:"input_parameters"`
}

// Reads reports whether Composio marks the tool as one that only reads. A tool without the hint
// counts as one that writes.
func (t Tool) Reads() bool {
	read := false
	for _, x := range t.Tags {
		switch x {
		case "readOnlyHint":
			read = true
		case "createHint", "updateHint", "destructiveHint":
			return false
		}
	}
	return read
}

// Marked reports whether Composio says at all what the tool does to the app's data.
func (t Tool) Marked() bool {
	return slices.ContainsFunc(t.Tags, func(x string) bool {
		return x == "readOnlyHint" || x == "createHint" || x == "updateHint" || x == "destructiveHint"
	})
}

// Page is one page of the list of apps.
type Page struct {
	Items []Toolkit `json:"items"`
	Next  string    `json:"next_cursor"`
	Total float64   `json:"total_items"`
}

// Toolkits lists the apps that match q, the most used first.
func (c *Client) Toolkits(ctx context.Context, q, cursor string, limit int) (Page, error) {
	v := url.Values{"sort_by": {"usage"}, "limit": {strconv.Itoa(limit)}}
	if q != "" {
		v.Set("search", q)
	}
	if cursor != "" {
		v.Set("cursor", cursor)
	}
	var p Page
	err := c.do(ctx, "GET", "/toolkits?"+v.Encode(), nil, &p)
	return p, err
}

// Toolkit is one app.
func (c *Client) Toolkit(ctx context.Context, slug string) (Toolkit, error) {
	var t Toolkit
	err := c.do(ctx, "GET", "/toolkits/"+url.PathEscape(slug), nil, &t)
	return t, err
}

// Accounts are the accounts smithy's user connected, the newest first.
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var out []Account
	v := url.Values{"user_ids": {User}, "limit": {"100"}, "order_by": {"created_at"}, "order_direction": {"desc"}}
	for range maxPages {
		var p struct {
			Items []Account `json:"items"`
			Next  string    `json:"next_cursor"`
		}
		if err := c.do(ctx, "GET", "/connected_accounts?"+v.Encode(), nil, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if p.Next == "" {
			break
		}
		v.Set("cursor", p.Next)
	}
	return out, nil
}

// Account is one account.
func (c *Client) Account(ctx context.Context, _, id string) (Account, error) {
	var a Account
	err := c.do(ctx, "GET", "/connected_accounts/"+url.PathEscape(id), nil, &a)
	return a, err
}

// Disconnect deletes an account and has the app take back what it granted.
func (c *Client) Disconnect(ctx context.Context, a Account) error {
	return c.do(ctx, "DELETE", "/connected_accounts/"+url.PathEscape(a.ID)+"?revoke_on_delete=true", nil, nil)
}

// Session makes a session that reaches only the apps in toolkits. What would go around that list or
// around smithy's questions is off: connecting apps from a chat, code that runs at Composio, raw
// requests with a person's sign-in, and tools Composio charges for.
func (c *Client) Session(ctx context.Context, toolkits []string) (string, error) {
	if toolkits == nil {
		toolkits = []string{}
	}
	off := map[string]any{"enable": false}
	var s struct {
		ID string `json:"session_id"`
	}
	err := c.do(ctx, "POST", "/tool_router/session", map[string]any{"user_id": User, "toolkits": map[string]any{"enable": toolkits},
		"manage_connections": off, "workbench": off, "proxy_execute": off, "instant": false}, &s)
	if err == nil && s.ID == "" {
		err = unread()
	}
	return s.ID, err
}

// Link is the page where a person signs in to an app, and the account that is active once they did.
func (c *Client) Link(ctx context.Context, session, toolkit string) (page, account string, err error) {
	var l struct {
		URL     string `json:"redirect_url"`
		Account string `json:"connected_account_id"`
	}
	if err := c.do(ctx, "POST", "/tool_router/session/"+url.PathEscape(session)+"/link", map[string]any{"toolkit": toolkit}, &l); err != nil {
		return "", "", err
	}
	if !isPage(l.URL) || l.Account == "" {
		return "", "", unread()
	}
	return l.URL, l.Account, nil
}

func isPage(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// Found is what a search says about one tool: what it does and what it takes.
type Found struct {
	Toolkit     string          `json:"toolkit"`
	Slug        string          `json:"tool_slug"`
	Description string          `json:"description"`
	Input       json.RawMessage `json:"input_schema"`
}

// Search finds the session's tools for a piece of work, the best first.
func (c *Client) Search(ctx context.Context, session, work string) ([]Found, error) {
	var r struct {
		Error   *string `json:"error"`
		Results []struct {
			Primary []string `json:"primary_tool_slugs"`
			Related []string `json:"related_tool_slugs"`
		} `json:"results"`
		Schemas map[string]Found `json:"tool_schemas"`
	}
	body := map[string]any{"queries": []any{map[string]any{"use_case": work}}, "search_strategy": "tool_search"}
	if err := c.do(ctx, "POST", "/tool_router/session/"+url.PathEscape(session)+"/search", body, &r); err != nil {
		return nil, err
	}
	var out []Found
	seen := map[string]bool{}
	for _, q := range r.Results {
		for _, s := range append(q.Primary, q.Related...) {
			if f, ok := r.Schemas[s]; ok && !seen[s] {
				seen[s] = true
				f.Slug = s
				out = append(out, f)
			}
		}
	}
	if len(out) == 0 && r.Error != nil && *r.Error != "" {
		return nil, &Error{Status: http.StatusBadGateway, msg: "Composio could not search: " + line(*r.Error)}
	}
	return out, nil
}

// Tool is one tool with its hints.
func (c *Client) Tool(ctx context.Context, slug string) (Tool, error) {
	var t Tool
	err := c.do(ctx, "GET", "/tools/"+url.PathEscape(slug), nil, &t)
	return t, err
}

// Execute runs a tool in the session and returns the app's answer. An app's own refusal is an error.
func (c *Client) Execute(ctx context.Context, session string, t Tool, args map[string]any) (json.RawMessage, error) {
	if args == nil {
		args = map[string]any{}
	}
	var r struct {
		Kind    string          `json:"result_type"`
		Data    json.RawMessage `json:"data"`
		Error   *string         `json:"error"`
		Message string          `json:"message"`
	}
	if err := c.do(ctx, "POST", "/tool_router/session/"+url.PathEscape(session)+"/execute", map[string]any{"tool_slug": t.Slug, "arguments": args}, &r); err != nil {
		return nil, err
	}
	switch {
	case r.Error != nil && *r.Error != "":
		return nil, &Error{Status: http.StatusOK, msg: line(*r.Error)}
	case r.Kind == "completed":
		return r.Data, nil
	case r.Kind == "input_required":
		return nil, &Error{Status: http.StatusOK, msg: "Composio wants a person's approval for this tool, and smithy did not ask for that. Look at the project's settings in Composio."}
	case r.Message != "":
		return nil, &Error{Status: http.StatusOK, msg: line(r.Message)}
	}
	return nil, &Error{Status: http.StatusOK, msg: "the tool failed and did not say why"}
}

// do sends one request.
func (c *Client) do(ctx context.Context, method, path string, body, into any) error {
	if c.Key == "" {
		return ErrNoKey
	}
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	base := c.Base
	if base == "" {
		base = Base
	}
	r, err := http.NewRequestWithContext(ctx, method, base+path, in)
	if err != nil {
		return &Error{msg: "the request to Composio could not be made"}
	}
	r.Header.Set("x-api-key", c.Key)
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	b, err := send(ctx, c.HTTP, r)
	if err != nil {
		return err
	}
	if into != nil && json.Unmarshal(b, into) != nil {
		return unread()
	}
	return nil
}

// send makes a request and returns what a success answered. A redirect is not followed: it would carry the
// key to wherever it points.
func send(ctx context.Context, by *http.Client, r *http.Request) ([]byte, error) {
	h := http.Client{}
	if by != nil {
		h = *by
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := h.Do(r)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return nil, ctx.Err()
		}
		return nil, &Error{msg: "Could not reach Composio. Check the connection and try again."}
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, &Error{msg: "The connection to Composio broke off. Try again."}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, refused(resp, b)
	}
	if len(b) > maxBody {
		return nil, &Error{Status: resp.StatusCode, msg: "The answer is over 8 MB. Ask for less at a time."}
	}
	return b, nil
}

func unread() error {
	return &Error{Status: http.StatusBadGateway, msg: "Composio answered something smithy cannot read. Update smithy, or try again later."}
}

// refused says what an answer that is not a success means and what to do.
func refused(resp *http.Response, body []byte) error {
	e := &Error{Status: resp.StatusCode}
	switch code := resp.StatusCode; {
	case code == http.StatusUnauthorized:
		e.msg = "Composio did not accept the key. Copy it again from Composio and change it in Apps."
	case code == http.StatusForbidden:
		e.msg = "The Composio key is not allowed to do this. A project key must be one that may manage sessions, tools and connected accounts."
	case code == http.StatusPaymentRequired:
		e.msg = "Your Composio plan has no calls left. Look at the usage in Composio."
	case code == http.StatusTooManyRequests:
		if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n > 0 {
			e.After = time.Duration(n) * time.Second
			e.msg = fmt.Sprintf("Too many requests to Composio. Try again in %d seconds.", n)
		} else {
			e.msg = "Too many requests to Composio. Try again in a minute."
		}
	case code >= 500:
		e.msg = fmt.Sprintf("Composio has a problem of its own (%d). Try again in a few minutes.", code)
	default:
		var j struct {
			Error struct {
				Message string `json:"message"`
				Fix     string `json:"suggested_fix"`
			} `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &j)
		said := j.Error.Message
		if said == "" {
			said = j.Message
		}
		if j.Error.Fix != "" {
			said = strings.TrimRight(said, ". ") + ". " + j.Error.Fix
		}
		if said == "" {
			said = "no reason given"
		}
		e.msg = fmt.Sprintf("Composio refused (%d): %s", code, line(said))
	}
	return e
}

// line is s on one line, without control characters, at most 400 characters.
func line(s string) string {
	return text.Clip(text.Clean(strings.Join(strings.Fields(s), " ")), 400)
}
