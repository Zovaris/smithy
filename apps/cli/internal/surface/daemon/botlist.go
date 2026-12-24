package daemon

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// maxBotSessions is how many of its newest sessions a bot is listed with.
const maxBotSessions = 12

// botList is every bot with its channels, routines and sessions; sc limits the last two to a project.
func (sv *Server) botList(r *http.Request, sc *scope) api.BotList {
	out := api.BotList{Bots: []api.BotInfo{}, Dir: bots.Dir(), Editable: r.Header.Get("X-Smithy-Who") == "local"}
	at := map[string]int{}
	for _, name := range bots.Names() {
		at[name] = len(out.Bots)
		out.Bots = append(out.Bots, botInfo(name))
	}
	of := func(name string) *api.BotInfo {
		if i, ok := at[cmp.Or(name, bots.Main)]; ok {
			return &out.Bots[i]
		}
		return nil
	}
	as := map[string]string{}
	for _, c := range connect.Read().Channels {
		if c.Mode != connect.ModeChat {
			continue
		}
		as[c.Key()] = c.As
		if b := of(c.As); b != nil {
			o := api.BotChannel{Name: text.Clean(c.Name), App: text.Clean(c.App), Error: text.Clean(c.Err)}
			if o.Error == "" && sv.Chat != nil {
				o.Error = text.Clean(sv.Chat.hub.Problem(c.Key()))
			}
			b.Channels = append(b.Channels, o)
		}
	}
	if sv.Workflows != nil {
		l, _ := sv.Workflows.Store.Tasks()
		for _, t := range l {
			if t.Task == nil || t.Task.Channel == "" || sc != nil && !sc.in(t.Dir) {
				continue
			}
			if b := of(cmp.Or(t.Task.Bot, as[t.Task.Channel])); b != nil {
				b.Routines = append(b.Routines, t)
			}
		}
	}
	open := sv.Pending()
	sv.mu.Lock()
	defer sv.mu.Unlock()
	whose := map[string]*api.BotInfo{}
	for _, s := range sv.sortedLocked() {
		if s.Bot == "" || s.Archived || sc != nil && !sc.in(s.Dir) {
			continue
		}
		b := of(s.Bot)
		if b == nil {
			continue
		}
		whose[s.ID] = b
		if s.Status == StatusWorking && b.State == "idle" {
			b.State = StatusWorking
		}
		if len(b.Sessions) < maxBotSessions {
			c := *s
			c.Instructions = ""
			b.Sessions = append(b.Sessions, c)
		}
	}
	for _, d := range open {
		if b := whose[d.Session]; b != nil {
			b.Waiting = append(b.Waiting, d)
			if b.State != "off" {
				b.State = StatusNeedsYou
			}
		}
	}
	return out
}

// botInfo is what the file of a bot says.
func botInfo(name string) api.BotInfo {
	o := api.BotInfo{Name: name, Path: bots.Path(name), State: "idle", Merges: bots.Manual, Channels: []api.BotChannel{}, Waiting: []Decision{}, Sessions: []Session{}, Routines: []workflow.TaskInfo{}}
	var err error
	if o.Text, o.Ours, err = bots.Text(name); err == nil {
		var b bots.Bot
		if b, err = bots.Load(name); err == nil {
			o.About, o.Effort, o.Skills, o.Face = text.Clean(b.About), b.Effort, b.Skills, b.Face
			if b.Role != "" {
				o.Runs = "role " + b.Role
			} else if b.Model.Agent != "" {
				o.Runs = strings.TrimSuffix(b.Model.Agent+":"+b.Model.Model, ":")
			}
			if mergesItself(name) {
				o.Merges = bots.Auto
			}
			_, _, _, err = botModel(b)
		}
	}
	if err != nil {
		o.Error, o.State = text.Clean(err.Error()), "off"
	}
	return o
}

// listBots is GET /v1/bots.
func (sv *Server) listBots(w http.ResponseWriter, r *http.Request) {
	sc, ok := sv.scoped(w, r)
	if ok {
		writeJSON(w, 200, sv.botList(r, sc))
	}
}

// putBot is PUT /v1/bots/{name}. Only this machine's token may, as with the channels: the file says what
// the agent is told and whether it merges by itself.
func (sv *Server) putBot(w http.ResponseWriter, r *http.Request) {
	var q api.BotEdit
	if !settingsGuard(w, r) || !readBodyN(w, r, &q, `{"text":…,"was":…}`, 256<<10) {
		return
	}
	name := r.PathValue("name")
	if now, _, _ := bots.Text(name); now != q.Was {
		writeJSON(w, 409, map[string]string{"error": "the bot " + text.Clean(name) + " exists or changed meanwhile: open it again"})
		return
	}
	if q.Channel != "" || q.NewChannel != "" {
		sv.putBotAt(w, r, name, q)
		return
	}
	if err := bots.Save(name, q.Text); err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	if !bots.Ships(name) { // a later bot with this name does not get its apps
		if err := closeApps(name); err != nil {
			writeJSON(w, 500, map[string]string{"error": "the bot is deleted, but its apps are still open to that name: " + text.Clean(err.Error())})
			return
		}
	}
	writeJSON(w, 200, sv.botList(r, nil))
}

// putBotAt writes a bot, new or not, and gives it the channel it answers in.
func (sv *Server) putBotAt(w http.ResponseWriter, r *http.Request, name string, q api.BotEdit) {
	m := api.NewBot{Name: name, Text: q.Text, Channel: q.Channel, New: q.NewChannel}
	b, err := sv.newBot(m)
	if q.Was != "" {
		b, err = bots.Check(name, q.Text)
	}
	if err == nil {
		m, err = botPlace(m, "", q.App)
	}
	if err == nil && q.Was != "" {
		err = bots.Save(name, q.Text)
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	var said string
	if q.Was == "" {
		said = sv.createBot(ctx, m, "")
	} else {
		said = sv.giveChannel(ctx, "The bot "+name+" is saved", m, b.About, "")
	}
	l := sv.botList(r, nil)
	l.Said = text.Clean(said)
	writeJSON(w, 200, l)
}

// deleteBot is DELETE /v1/bots/{name}: it refuses a bot that a channel still names.
func (sv *Server) deleteBot(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	name := r.PathValue("name")
	if !bots.Ships(name) {
		for _, c := range connect.Read().Channels {
			if c.As == name {
				writeJSON(w, 409, map[string]string{"error": "the channel " + text.Clean(c.Name) + " uses this bot: give it another one first"})
				return
			}
		}
	}
	if err := bots.Remove(name); err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, sv.botList(r, nil))
}
