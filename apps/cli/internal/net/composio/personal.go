package composio

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Connect is Composio's MCP server for personal keys (ck_), the ones of its plan "For You".
const Connect = "https://connect.composio.dev"

// Personal calls that server. Of its tools it uses four: find actions, read what they take, run them, and
// manage the sign-ins. The others (a remote shell, a workbench, raw requests, saved skills, feedback) are
// not reached from here. What the server says to an agent, its instructions and next steps, is left out:
// only slugs, descriptions, schemas and results are read.
//
// The server knows no sessions limited to some apps, so a session here is the list of its apps, and Search
// and Execute hold to it.
type Personal struct {
	Key     string
	Base    string // replaces both addresses, for tests
	HTTP    *http.Client
	Catalog *Catalog
}

// Toolkits lists the apps whose name has q. The cursor is how many came before.
func (p *Personal) Toolkits(ctx context.Context, q, cursor string, limit int) (Page, error) {
	if p.Key == "" {
		return Page{}, ErrNoKey
	}
	all, err := p.Catalog.list(ctx, p.HTTP, p.Base)
	if err != nil {
		return Page{}, err
	}
	q = strings.ToLower(q)
	var hit []Toolkit
	for _, t := range all {
		if strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(t.Slug, q) {
			hit = append(hit, t)
		}
	}
	at, _ := strconv.Atoi(cursor)
	at = min(max(at, 0), len(hit))
	end := min(at+limit, len(hit))
	out := Page{Items: hit[at:end], Total: float64(len(hit))}
	if end < len(hit) {
		out.Next = strconv.Itoa(end)
	}
	return out, nil
}

// Toolkit is one app.
func (p *Personal) Toolkit(ctx context.Context, slug string) (Toolkit, error) {
	all, err := p.Catalog.list(ctx, p.HTTP, p.Base)
	if err != nil {
		return Toolkit{}, err
	}
	if i := slices.IndexFunc(all, func(t Toolkit) bool { return t.Slug == slug }); i >= 0 {
		return all[i], nil
	}
	return Toolkit{}, &Error{Status: http.StatusNotFound, msg: "Composio has no app " + line(slug) + "."}
}

// Accounts are all the accounts of the key's owner. The server only tells about apps it is asked for by
// name, so it is asked for all of them.
func (p *Personal) Accounts(ctx context.Context) ([]Account, error) {
	all, err := p.Catalog.list(ctx, p.HTTP, p.Base)
	if err != nil {
		return nil, err
	}
	var out []Account
	for part := range slices.Chunk(all, 1000) {
		names := make([]string, len(part))
		for i, t := range part {
			names[i] = t.Slug
		}
		l, err := p.accounts(ctx, names...)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

// Account is one account of app.
func (p *Personal) Account(ctx context.Context, app, id string) (Account, error) {
	l, err := p.accounts(ctx, app)
	if err != nil {
		return Account{}, err
	}
	if i := slices.IndexFunc(l, func(a Account) bool { return a.ID == id }); i >= 0 {
		return l[i], nil
	}
	return Account{}, &Error{Status: http.StatusNotFound, msg: "Composio does not know this sign-in any more."}
}

func (p *Personal) accounts(ctx context.Context, apps ...string) ([]Account, error) {
	do := make([]connection, len(apps))
	for i, a := range apps {
		do[i] = connection{Name: a, Action: "list"}
	}
	r, err := p.manage(ctx, do...)
	if err != nil {
		return nil, err
	}
	var out []Account
	for _, a := range apps {
		out = append(out, r[a].list(a)...)
	}
	return out, nil
}

// connection is one thing to do with the sign-ins of an app: list, add or remove.
type connection struct {
	Name    string `json:"name"`
	Action  string `json:"action"`
	Account string `json:"account_id,omitempty"`
}

// connected is what came of it. Status is about the request, not about the accounts: a list of none says
// "initiated".
type connected struct {
	Status   string `json:"status"`
	Page     string `json:"redirect_url"`
	Error    string `json:"error_message"`
	Accounts []struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Default bool   `json:"is_default"`
	} `json:"accounts"`
}

// list is c's accounts of app, the one Composio uses by default first.
func (c connected) list(app string) []Account {
	var out []Account
	for _, x := range c.Accounts {
		a := Account{ID: x.ID, Status: strings.ToUpper(x.Status)}
		a.Toolkit.Slug = app
		if x.Default {
			out = slices.Insert(out, 0, a)
		} else {
			out = append(out, a)
		}
	}
	return out
}

func (p *Personal) manage(ctx context.Context, do ...connection) (map[string]connected, error) {
	var r struct {
		Results map[string]connected `json:"results"`
	}
	failed, err := p.call(ctx, "COMPOSIO_MANAGE_CONNECTIONS", map[string]any{"toolkits": do}, &r)
	if err != nil {
		return nil, err
	}
	for _, d := range do {
		x, ok := r.Results[d.Name]
		if why := cmp.Or(x.Error, failed); !ok && why == "" {
			return nil, unread()
		} else if !ok || x.Error != "" {
			return nil, &Error{Status: http.StatusBadGateway, msg: "Composio refused: " + line(why)}
		}
	}
	return r.Results, nil
}

// Disconnect deletes an account.
func (p *Personal) Disconnect(ctx context.Context, a Account) error {
	_, err := p.manage(ctx, connection{Name: a.Toolkit.Slug, Action: "remove", Account: a.ID})
	return err
}

// Session is the list of the apps that the calls made with it may reach.
func (p *Personal) Session(_ context.Context, toolkits []string) (string, error) {
	return strings.Join(toolkits, ","), nil
}

// Link is the page where a person signs in to an app, and the account that is active once they did.
func (p *Personal) Link(ctx context.Context, _, toolkit string) (page, account string, err error) {
	t, err := p.Toolkit(ctx, toolkit)
	switch {
	case err != nil:
		return "", "", err
	case t.NoAuth:
		return "", "", &Error{Status: http.StatusBadRequest, msg: t.Name + " needs no sign-in."}
	case t.NeedsSetup():
		return "", "", &Error{Status: http.StatusBadRequest, msg: "Composio has no sign-in of its own for " + t.Name + ". Make one in Composio first."}
	}
	had, err := p.accounts(ctx, toolkit)
	if err != nil {
		return "", "", err
	}
	r, err := p.manage(ctx, connection{Name: toolkit, Action: "add"})
	if err != nil {
		return "", "", err
	}
	for _, a := range r[toolkit].list(toolkit) {
		if !slices.ContainsFunc(had, func(h Account) bool { return h.ID == a.ID }) && isPage(r[toolkit].Page) {
			return r[toolkit].Page, a.ID, nil
		}
	}
	return "", "", unread()
}

// Search finds actions for a piece of work in the session's apps. The server looks in all of its apps, so
// it is asked for the work and then for the work in each of them.
func (p *Personal) Search(ctx context.Context, session, work string) ([]Found, error) {
	apps := strings.Split(session, ",")
	ask := []any{map[string]any{"use_case": work}}
	for _, a := range apps {
		ask = append(ask, map[string]any{"use_case": work + " in " + a})
	}
	var r struct {
		Results []struct {
			Primary []string `json:"primary_tool_slugs"`
			Related []string `json:"related_tool_slugs"`
		} `json:"results"`
		Schemas map[string]Found `json:"tool_schemas"`
	}
	failed, err := p.call(ctx, "COMPOSIO_SEARCH_TOOLS", map[string]any{"queries": ask, "search_strategy": "tool_search"}, &r)
	if err != nil {
		return nil, err
	}
	var slugs []string
	add := func(l []string) {
		for _, s := range l {
			if slices.Contains(apps, strings.ToLower(r.Schemas[s].Toolkit)) && !slices.Contains(slugs, s) {
				slugs = append(slugs, s)
			}
		}
	}
	for _, q := range r.Results {
		add(q.Primary)
	}
	for _, q := range r.Results {
		add(q.Related)
	}
	if len(slugs) == 0 && failed != "" {
		return nil, &Error{Status: http.StatusBadGateway, msg: "Composio could not search: " + line(failed)}
	}
	slugs = slugs[:min(len(slugs), 10)]
	var short []string // the ones it told about without their arguments
	for _, s := range slugs {
		if len(r.Schemas[s].Input) == 0 {
			short = append(short, s)
		}
	}
	if len(short) > 0 {
		full, _, err := p.schemas(ctx, short...)
		if err != nil {
			return nil, err
		}
		for s, f := range full {
			r.Schemas[s] = f
		}
	}
	var out []Found
	for _, s := range slugs {
		f := r.Schemas[s]
		f.Slug, f.Toolkit = s, strings.ToLower(f.Toolkit)
		if len(f.Input) > 0 && slices.Contains(apps, f.Toolkit) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (p *Personal) schemas(ctx context.Context, slugs ...string) (map[string]Found, string, error) {
	var r struct {
		Schemas map[string]Found `json:"tool_schemas"`
	}
	failed, err := p.call(ctx, "COMPOSIO_GET_TOOL_SCHEMAS", map[string]any{"tool_slugs": slugs}, &r)
	return r.Schemas, failed, err
}

// Tool is one tool. It never has hints: Composio gives them only to the key of a project.
func (p *Personal) Tool(ctx context.Context, slug string) (Tool, error) {
	l, _, err := p.schemas(ctx, slug)
	if err != nil {
		return Tool{}, err
	}
	f, ok := l[slug]
	if !ok || f.Toolkit == "" {
		return Tool{}, &Error{Status: http.StatusNotFound, msg: "Composio has no action " + line(slug) + "."}
	}
	t := Tool{Slug: slug, Input: f.Input}
	t.Toolkit.Slug = strings.ToLower(f.Toolkit)
	return t, nil
}

// Execute runs a tool of one of the session's apps with the account the person connected, always named:
// without one Composio may use an account of its own and charge the person's wallet.
func (p *Personal) Execute(ctx context.Context, session string, t Tool, args map[string]any) (json.RawMessage, error) {
	app := t.Toolkit.Slug
	if app == "" || !slices.Contains(strings.Split(session, ","), app) {
		return nil, &Error{Status: http.StatusForbidden, msg: line(app) + " is not one of the apps of this conversation."}
	}
	if args == nil {
		args = map[string]any{}
	}
	run := map[string]any{"tool_slug": t.Slug, "arguments": args}
	has, err := p.accounts(ctx, app)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(has, Account.Active); i >= 0 {
		run["account"] = has[i].ID
	} else if k, err := p.Toolkit(ctx, app); err != nil || !k.NoAuth {
		return nil, &Error{Status: http.StatusOK, msg: app + " is not connected. The person signs in to it on smithy's Apps page."}
	}
	var r struct {
		Results []struct {
			Error    string `json:"error"`
			Response *struct {
				OK    bool            `json:"successful"`
				Data  json.RawMessage `json:"data"`
				Error string          `json:"error"`
			} `json:"response"`
		} `json:"results"`
	}
	failed, err := p.call(ctx, "COMPOSIO_MULTI_EXECUTE_TOOL", map[string]any{"tools": []any{run}, "sync_response_to_workbench": false}, &r)
	if err != nil {
		return nil, err
	}
	if len(r.Results) == 1 {
		x := r.Results[0]
		if x.Response != nil && x.Response.OK && x.Error == "" {
			return x.Response.Data, nil
		}
		if x.Response != nil {
			failed = cmp.Or(x.Response.Error, failed)
		}
		failed = cmp.Or(x.Error, failed)
	}
	return nil, &Error{Status: http.StatusOK, msg: cmp.Or(line(failed), "the tool failed and did not say why")}
}

// call runs one tool of the server and decodes its data into v. failed is what it says went wrong: it can
// come with data, as when one of several slugs does not exist. The server keeps no state between requests
// and asks for no handshake.
func (p *Personal) call(ctx context.Context, tool string, args, v any) (failed string, err error) {
	if p.Key == "" {
		return "", ErrNoKey
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", cmp.Or(p.Base, Connect)+"/mcp", bytes.NewReader(body))
	if err != nil {
		return "", &Error{msg: "the request to Composio could not be made"}
	}
	r.Header.Set("x-consumer-api-key", p.Key)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("MCP-Protocol-Version", "2025-06-18")
	b, err := send(ctx, p.HTTP, r)
	if err != nil {
		return "", err
	}
	var m struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if json.Unmarshal(reply(b), &m) != nil {
		return "", unread()
	}
	if m.Error != nil {
		return "", &Error{Status: http.StatusBadGateway, msg: "Composio refused: " + cmp.Or(line(m.Error.Message), "no reason given")}
	}
	var said struct {
		OK    bool            `json:"successful"`
		Data  json.RawMessage `json:"data"`
		Error *string         `json:"error"`
	}
	if len(m.Result.Content) == 0 || json.Unmarshal([]byte(m.Result.Content[0].Text), &said) != nil {
		return "", unread()
	}
	if !said.OK {
		failed = "no reason given"
		if said.Error != nil {
			failed = cmp.Or(*said.Error, failed)
		}
	}
	if len(said.Data) > 0 && json.Unmarshal(said.Data, v) != nil {
		return "", unread()
	}
	return failed, nil
}

// reply is the JSON-RPC answer in b: the body itself, or the last event of an event stream that is one.
func reply(b []byte) []byte {
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		return b
	}
	var out, event []byte
	in := bytes.NewBuffer(b)
	for {
		l, err := in.ReadBytes('\n')
		l = bytes.TrimRight(l, "\r\n")
		if d, ok := bytes.CutPrefix(l, []byte("data:")); ok {
			event = append(append(event, bytes.TrimPrefix(d, []byte(" "))...), '\n')
		}
		if len(l) == 0 || err == io.EOF {
			var m struct {
				ID json.RawMessage `json:"id"`
			}
			if json.Unmarshal(event, &m) == nil && string(m.ID) == "1" {
				out = event
			}
			event = nil
		}
		if err != nil {
			return out
		}
	}
}
