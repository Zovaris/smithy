package testkit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
)

// Discord is a fake Discord server (guild 1) with a bot, user 77: the REST calls smithy makes and the
// Gateway, on one address.
type Discord struct {
	mu    sync.Mutex
	next  int
	of    map[string]string // the channel of each thread
	posts []DiscordPost
	// NoFiles refuses attachments, as for a bot invited without that permission.
	NoFiles bool
	conn    *wsframe.Conn
	seq     int
}

// DiscordPost is a message the bot sent in Place, a channel or thread id, of Channel; Text is what it
// reads now.
type DiscordPost struct {
	ID, Place, Channel, Text string
	Buttons                  map[string]string // label to custom_id
	File                     string            // the text of the file sent with it
}

func (d *Discord) id() string { d.next++; return strconv.Itoa(9000 + d.next) }

func (d *Discord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Upgrade") != "" {
		d.gateway(w, r)
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var body struct {
		Content    string
		Components []struct {
			Components []struct {
				Label string
				ID    string `json:"custom_id"`
			}
		}
	}
	file := ""
	if payload := r.FormValue("payload_json"); payload != "" {
		_ = json.Unmarshal([]byte(payload), &body)
		if d.NoFiles {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Missing Permissions","code":50013}`))
			return
		}
		if f, _, err := r.FormFile("files[0]"); err == nil {
			b, _ := io.ReadAll(f)
			file = string(b)
		}
	} else {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	reply := func(v map[string]string) { _ = json.NewEncoder(w).Encode(v) }
	switch last := p[len(p)-1]; {
	case r.Method == "GET" && len(p) == 2:
		reply(map[string]string{"id": p[1], "guild_id": "1"})
	case last == "threads":
		id := d.id()
		if d.of == nil {
			d.of = map[string]string{}
		}
		d.of[id] = p[1]
		reply(map[string]string{"id": id})
	case last == "messages":
		m := DiscordPost{ID: d.id(), Place: p[1], Channel: cmp.Or(d.of[p[1]], p[1]), Text: body.Content, File: file, Buttons: map[string]string{}}
		for _, row := range body.Components {
			for _, b := range row.Components {
				m.Buttons[b.Label] = b.ID
			}
		}
		d.posts = append(d.posts, m)
		reply(map[string]string{"id": m.ID})
	case r.Method == "PATCH":
		for i := range d.posts {
			if d.posts[i].ID == last {
				d.posts[i].Text = body.Content
			}
		}
		reply(map[string]string{"id": last})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (d *Discord) gateway(w http.ResponseWriter, r *http.Request) {
	c, err := wsframe.Accept(w, r)
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.WriteText([]byte(`{"op":10,"d":{"heartbeat_interval":60000}}`))
	if _, err := c.Read(time.Time{}); err != nil { // identify
		return
	}
	_ = c.WriteText([]byte(`{"op":0,"s":1,"t":"READY","d":{"user":{"id":"77"}}}`))
	d.mu.Lock()
	d.conn = c
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		if d.conn == c {
			d.conn = nil
		}
		d.mu.Unlock()
	}()
	for {
		b, err := c.Read(time.Time{})
		if err != nil {
			return
		}
		if bytes.HasPrefix(b, []byte(`{"d":`)) && bytes.Contains(b, []byte(`"op":1`)) { // heartbeat
			_ = c.WriteText([]byte(`{"op":11}`))
		}
	}
}

// Connected reports whether the bot is on the Gateway.
func (d *Discord) Connected() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.conn != nil }

func (d *Discord) dispatch(kind string, data map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return // as on Discord: what happens while the bot is away does not reach it
	}
	d.seq++
	b, _ := json.Marshal(map[string]any{"op": 0, "s": d.seq + 1, "t": kind, "d": data})
	_ = d.conn.WriteText(b)
}

// Say is user writing text in place.
func (d *Discord) Say(place, user, text string) {
	d.mu.Lock()
	id := d.id()
	d.mu.Unlock()
	d.dispatch("MESSAGE_CREATE", map[string]any{"id": id, "channel_id": place, "guild_id": "1", "author": map[string]string{"id": user}, "content": text})
}

// Press is user pressing the button named label under p.
func (d *Discord) Press(p DiscordPost, label, user string) {
	d.dispatch("INTERACTION_CREATE", map[string]any{"id": "11", "token": "tok", "type": 3, "guild_id": "1", "member": map[string]any{"user": map[string]string{"id": user}},
		"data": map[string]string{"custom_id": p.Buttons[label]}, "message": map[string]string{"id": p.ID, "channel_id": p.Place}})
}

// Posts are the bot's messages so far, oldest first.
func (d *Discord) Posts() []DiscordPost {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.posts)
}
