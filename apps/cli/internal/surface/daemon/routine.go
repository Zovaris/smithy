package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// This file is a bot's routines: tasks with a chat channel, started at set times or by something that happens. Each run is a session of the bot, and
// what it says at the end opens a thread in the channel, where people go on with it.

// nothingToSay as the last line of a routine's answer keeps the run out of the channel.
const nothingToSay = "NO_REPLY"

// maxRoutineFails is how many failed runs in a row turn a routine off.
const maxRoutineFails = 3

const (
	startRoutine = "Turn it on"
	leaveRoutine = "Leave it"
)

// routineEnd is the event of a run's end; Text "" posts nothing.
type routineEnd struct {
	Routine string `json:"routine"`
	Channel string `json:"channel"`
	Text    string `json:"text,omitempty"`
}

// routine is schedule name when it is a bot's.
func (sv *Server) routine(name string) (workflow.Schedule, bool) {
	if name == "" || sv.Workflows == nil {
		return workflow.Schedule{}, false
	}
	sc, _, err := sv.Workflows.Store.GetSchedule(name)
	return sc, err == nil && sc.Task != nil && sc.Task.Channel != ""
}

// startRoutine starts the session of a routine's run, as its bot and with the channel's project and prompt;
// ok is false for any other session step.
func (sv *Server) startRoutine(c workflow.SessionCall) (id string, ok bool, err error) {
	sc, ok := sv.routine(c.Schedule)
	if !ok {
		return "", false, nil
	}
	ch, key := connect.Channel{}, webChannel
	if sc.Task.Channel != webChannel {
		if ch, err = connect.Find(sc.Task.Channel); err != nil {
			return "", true, err
		}
		key = ch.Key()
	}
	b, err := bots.Load(cmp.Or(sc.Task.Bot, ch.As))
	if err != nil {
		return "", true, err
	}
	agent, model, effort, err := botModel(b)
	if err != nil {
		return "", true, err
	}
	if c.Agent != "" {
		agent, model = c.Agent, c.Model
	}
	dir := cmp.Or(sc.Dir, ch.Project)
	if err := hasFolder(dir); err != nil {
		return "", true, err
	}
	msg := c.Prompt + "\n\nThis is your routine " + sc.Name + ", started by itself, so nobody is here to answer you now. What you answer is posted in the channel. When there is nothing the people there need to know, end with a line that says only " + nothingToSay + ", and nothing is posted."
	s, err := sv.newSessionIn(seat{bot: b.Name, channel: key, routine: sc.Name}, "", agent, model, cmp.Or(c.Effort, effort), dir, msg, "routine:"+sc.Name, chatInstructions(b, ch.Prompt))
	return s.ID, true, err
}

// routineEnded records what a routine's run posts, and turns the routine off after several failures; false
// for any other run. A failure is always told.
func (sv *Server) routineEnded(r workflow.Record) bool {
	sc, ok := sv.routine(r.Schedule)
	if !ok || r.Status == workflow.StatusSkipped {
		return false
	}
	id := ""
	for _, s := range r.Steps {
		if s.Kind == workflow.KindSession {
			id = s.Output
		}
	}
	end := routineEnd{Routine: sc.Name, Channel: sc.Task.Channel}
	why := r.Error
	if s, ok := sv.session(id); ok && s.Status == StatusFailed && s.Detail != "" {
		why = s.Detail
	}
	failed := r.Status != workflow.StatusOK
	fails, _ := sv.Workflows.Store.Ended(sc.Name, failed)
	if failed {
		end.Text = "The routine " + sc.Name + " failed: " + cmp.Or(line1(why, 300), "it gave no reason") + "."
		if fails >= maxRoutineFails && sv.Workflows.Store.DisableSchedule(sc.Name) == nil {
			end.Text += "\nIt failed " + strconv.Itoa(fails) + " times in a row, so I turned it off. Ask me in the channel to turn it on again once that is fixed."
		}
	} else if end.Text = sv.lastAnswer(id); quiet(end.Text) {
		end.Text = ""
		_, _ = sv.SetSessionArchived(id, true) // nobody has to read it
	}
	if failed && end.Channel == webChannel {
		sv.mu.Lock()
		sv.tellChatLocked(id, end.Text)
		sv.mu.Unlock()
	}
	_, _ = sv.Append(KindRoutine, id, end)
	return true
}

// quiet reports an answer that asks to post nothing.
func quiet(s string) bool {
	s = strings.TrimSpace(s)
	return strings.Trim(s[strings.LastIndexByte(s, '\n')+1:], " `*.") == nothingToSay
}

// lastAnswer is the last thing the agent of session id said.
func (sv *Server) lastAnswer(id string) string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil {
		for i := len(l.history) - 1; i >= 0; i-- {
			if l.history[i].Role == "agent" {
				return l.history[i].Text
			}
		}
	}
	return ""
}

// routineNote handles the events of a routine's run: until it ends nothing it says is posted, unless it asks
// something, which opens its thread. It reports whether e needs nothing else.
func (sv *Server) routineNote(ctx context.Context, h *connect.Hub, buf map[string]string, e store.Event) bool {
	running := "routine|" + e.Session
	switch e.Kind {
	case KindSessionStarted:
		var s Session
		if json.Unmarshal(e.Data, &s) == nil && s.Routine != "" {
			buf[running] = "1"
		}
	case KindAsked:
		if s, ok := sv.session(e.Session); ok && s.Routine != "" {
			_ = h.Open(ctx, s.Channel, s.ID, s.Routine) // else it is asked where the other questions are
		}
	case KindRoutine:
		delete(buf, running)
		var r routineEnd
		if json.Unmarshal(e.Data, &r) != nil || r.Text == "" || r.Channel == webChannel {
			return true
		}
		to := cmp.Or(e.Session, "routine/"+r.Routine)
		key := strconv.FormatInt(e.Seq, 10)
		if err := h.Open(ctx, r.Channel, to, r.Routine); err != nil {
			h.Notify(ctx, connect.Note{Key: "routine|" + key, Kind: "workflow", Title: "Routine " + r.Routine, Text: lines(r.Text, 3000) + "\nNot posted in its channel: " + line1(err.Error(), 200)})
			return true
		}
		h.Reply(ctx, to, key, r.Text)
		return true
	case KindSessionText, KindSessionMessage, KindSessionStatus, KindSessionCache, KindSessionTool:
		return buf[running] != ""
	}
	return false
}

// Routine is the MCP tool routine: it lists or stops the routines of the session's channel, or asks there
// whether to turn one on.
func (sv *Server) Routine(_ context.Context, key string, q api.RoutineReq) (string, error) {
	s, err := sv.chatSession(key)
	switch {
	case err != nil:
		return "", err
	case sv.Workflows == nil:
		return "", errors.New("schedules are off in this daemon")
	case s.Channel == "":
		return "", fmt.Errorf("%w: this thread is from before routines existed; ask for it in a new one", errBadRequest)
	case q.Action != "list" && sv.alone(s):
		return "", fmt.Errorf("%w: no person is in this conversation to ask for a routine", errBusDenied)
	}
	st := sv.Workflows.Store
	if q.Action == "list" {
		return sv.routines(s)
	}
	old, mine := sv.routine(q.Name)
	mine = mine && old.Task.Channel == s.Channel && cmp.Or(old.Task.Bot, bots.Main) == cmp.Or(s.Bot, bots.Main)
	if !mine && (q.Action == "on" || q.Action == "off") {
		return "", fmt.Errorf("%w: you have no routine %s in this channel", errBadRequest, line1(q.Name, 60))
	}
	switch q.Action {
	case "off":
		if err := st.DisableSchedule(q.Name); err != nil {
			return "", err
		}
		sv.Hub().Publish(TopicWorkflows, map[string]string{"workflow": old.Workflow})
		return "Off. " + q.Name + " runs no more until it is turned on again.", nil
	case "on":
		return sv.askRoutine(s, old)
	case "add":
	default:
		return "", fmt.Errorf("%w: action must be add, on, off or list", errBadRequest)
	}
	if _, _, err := st.GetSchedule(q.Name); err == nil && !mine {
		return "", fmt.Errorf("%w: the name %s is taken; use another one", errBadRequest, line1(q.Name, 60))
	}
	if why := proof.Secret(q.Prompt); why != "" {
		return "", fmt.Errorf("%w: it looks like it carries a secret (%s); leave that out", errBadRequest, why)
	}
	if strings.Contains(q.Prompt, "{{") {
		return "", fmt.Errorf("%w: the prompt takes no {{templates}}", errBadRequest)
	}
	sc := workflow.Schedule{Name: q.Name, Workflow: workflow.TaskPrefix + q.Name, Cron: q.Cron, TZ: q.TZ, Dir: s.Dir,
		Task: &workflow.Task{Prompt: strings.TrimSpace(q.Prompt), Bot: s.Bot, Channel: s.Channel}}
	if q.Event != "" {
		sc.GitHub = &workflow.GitHubTrigger{Event: q.Event, Label: q.Label}
	}
	if err := sc.Validate(); err != nil {
		return "", fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return sv.askRoutine(s, sc)
}

// alone reports a conversation no person is in: a routine's run or another bot's question, until somebody
// writes there.
func (sv *Server) alone(s Session) bool {
	return (s.Routine != "" || s.Parent != "") && !sv.answered(s.ID)
}

// answered reports whether anyone wrote in session id after what started it.
func (sv *Server) answered(id string) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	n := 0
	if l := sv.sessions[id]; l != nil {
		for _, x := range l.history {
			if x.Role == "user" {
				n++
			}
		}
	}
	return n > 1
}

// maxOwnRoutines is how many routines a bot has on in a channel before it has to ask for another.
const maxOwnRoutines = 5

// askRoutine asks in the thread of s whether sc is turned on, with all that it does. A bot in auto mode turns
// its first few on by itself.
func (sv *Server) askRoutine(s Session, sc workflow.Schedule) (string, error) {
	if mergesItself(cmp.Or(s.Bot, bots.Main)) && sv.routinesOn(s) < maxOwnRoutines {
		said, err := sv.turnOn(sc)
		if err != nil {
			return "", err
		}
		return said + " You work in auto mode, so nobody was asked. Tell them what it does and when, and that they can have you turn it off.", nil
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	ask := "Turn on the routine " + sc.Name + "?\nIt runs " + sc.Words() + "." + firstRun(sc) + "\n" + sc.Task.Prompt
	err := sv.askDecision(Decision{ID: "routine:" + sc.Name + "/" + hex.EncodeToString(b), Question: ask, Options: []string{startRoutine, leaveRoutine}, Session: s.ID, Starts: &sc})
	return "Asked with a button in the chat. It runs only once a person presses it.", err
}

func firstRun(sc workflow.Schedule) string {
	n := sc.NextRun(time.Now())
	if n.IsZero() {
		return ""
	}
	return " Next: " + n.Format("Mon 2 Jan 15:04 MST") + "."
}

// answerRoutine carries out a person's answer to askRoutine and says in the thread what came of it.
func (sv *Server) answerRoutine(d Decision, o Outcome) {
	if d.Starts == nil || o.Answer != startRoutine {
		return
	}
	said, err := sv.turnOn(*d.Starts)
	if err != nil {
		said = "The routine was not turned on: " + line1(err.Error(), 300)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.tellChatLocked(d.Session, said)
}

// turnOn saves routine sc and starts its schedule.
func (sv *Server) turnOn(sc workflow.Schedule) (string, error) {
	now := time.Now()
	err := sv.Workflows.Store.SaveTask(sc, now)
	if err == nil {
		err = sv.Workflows.Store.EnableSchedule(sc.Name, now)
	}
	sv.Hub().Publish(TopicWorkflows, map[string]string{"workflow": workflow.TaskPrefix + sc.Name})
	return "The routine " + sc.Name + " is on: " + sc.Words() + "." + firstRun(sc), err
}

// routinesOn counts the routines that run in the channel of s as its bot.
func (sv *Server) routinesOn(s Session) (n int) {
	for _, sc := range sv.Workflows.Store.Enabled() {
		if sc.Task != nil && sc.Task.Channel == s.Channel && cmp.Or(sc.Task.Bot, bots.Main) == cmp.Or(s.Bot, bots.Main) {
			n++
		}
	}
	return n
}

// routines lists what the bot of s does by itself in its channel.
func (sv *Server) routines(s Session) (string, error) {
	ts, err := sv.Workflows.Store.Tasks()
	if err != nil {
		return "", err
	}
	var out []string
	for _, t := range ts {
		if t.Task == nil || t.Task.Channel != s.Channel || cmp.Or(t.Task.Bot, bots.Main) != cmp.Or(s.Bot, bots.Main) {
			continue
		}
		l := "- " + t.Name + ": " + t.Every
		if t.Enabled {
			l += ", on." + firstRun(t.Schedule)
		} else {
			l += ", off."
		}
		if t.Last != nil {
			l += " Last run: " + t.Last.Status + "."
		}
		out = append(out, l+" "+line1(t.Task.Prompt, 300))
	}
	if len(out) == 0 {
		return "No routines in this channel.", nil
	}
	return strings.Join(out, "\n"), nil
}
