package daemon

import (
	"errors"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// Who merges what a bot built, as a person says it in a chat.
var modes = map[string]struct{ merge, ask, yes, now string }{
	"auto": {auto.MergeMain, "Switch to auto mode?\nI merge what I build into the main branch once its checks pass, and show you the result here. It counts for every bot that has no mode of its own, and for unattended work.",
		"Switch to auto", "Auto mode is on. I merge what passes its checks."},
	"manual": {"manual", "Switch to manual mode?\nI ask you here before each merge. It counts for every bot that has no mode of its own, and for unattended work.",
		"Switch to manual", "Manual mode is on. I ask you before each merge."},
}

const keepMode = "Leave it"

func modeOf(id string) (mode, key string, ok bool) {
	rest, ok := strings.CutPrefix(id, "mode:")
	mode, key, two := strings.Cut(rest, "/")
	return mode, key, ok && two && modes[mode].merge != ""
}

// askMode asks in the chat thread of session whether to change the mode, in words of its own.
func (sv *Server) askMode(mode, id, session string) error {
	sv.mu.Lock()
	l, bot := sv.sessions[session], ""
	if l != nil {
		bot = l.s.Bot
	}
	sv.mu.Unlock()
	if l == nil {
		return errors.New("only a chat session asks to change the mode")
	}
	if b, err := bots.Load(bot); bot != "" && err == nil && b.Autonomy != "" && b.Autonomy != mode {
		return errors.New("the bot " + bot + " has a mode of its own, " + b.Autonomy + ", which goes before this one: the person changes it on the bot's page")
	}
	if config.Get("auto.merge", "manual") == modes[mode].merge {
		return errors.New("it is in " + mode + " mode already")
	}
	return sv.askDecision(Decision{ID: id, Question: modes[mode].ask, Options: []string{modes[mode].yes, keepMode}, Session: session})
}

// answerMode carries out a person's answer to askMode.
func answerMode(d Decision, o Outcome) error {
	mode, _, _ := modeOf(d.ID)
	if o.Answer != modes[mode].yes {
		return nil
	}
	_, _, _, err := config.Apply(false, "auto.merge", modes[mode].merge)
	return err
}

// RouteChat returns a Route that carries out what a person answered to a chat session's own questions, a
// model for everything, a merge, a routine or a bot, and gives next the rest.
func (sv *Server) RouteChat(next func(Decision, Outcome) error) func(Decision, Outcome) error {
	return func(d Decision, o Outcome) error {
		switch {
		case strings.HasPrefix(d.ID, "model:"):
			sv.answerModel(d, o)
			return nil
		case strings.HasPrefix(d.ID, "pr:"):
			go sv.answerMerge(d, o)
			return nil
		case strings.HasPrefix(d.ID, "routine:"):
			sv.answerRoutine(d, o)
			return nil
		case strings.HasPrefix(d.ID, "bot:"):
			go sv.answerBot(d, o)
			return nil
		case next == nil:
			return nil
		}
		return next(d, o)
	}
}
