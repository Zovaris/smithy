package daemon

import (
	"errors"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// How smithy builds ideas, as a person says it in a chat: auto merges by itself, manual leaves that to
// them. Building itself stays on in both.
var modes = map[string]struct{ merge, ask, yes, now string }{
	"auto": {auto.MergeMain, "Switch to auto mode?\nI build what you approve, show you what it does and merge it into the main branch once its checks pass. A change you ask for here is built without another yes, unless it adds packages or tools.",
		"Switch to auto", "Auto mode is on. I merge what passes its checks and show you each result here."},
	"manual": {"manual", "Switch to manual mode?\nI build what you approve and show you what it does. You decide each merge here.",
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
	known := sv.sessions[session] != nil
	sv.mu.Unlock()
	if !known {
		return errors.New("only a chat session asks to change the mode")
	}
	if config.Get("auto.merge", "manual") == modes[mode].merge && auto.Enabled() {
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
	if _, _, _, err := config.Apply(false, "auto.merge", modes[mode].merge); err != nil {
		return err
	}
	return auto.SetEnabled(true)
}
