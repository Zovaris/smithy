package daemon

import (
	"fmt"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
)

// webChannel is the channel of a conversation with a bot held in smithy itself instead of a chat app. A
// routine asked for there answers in a conversation of its own, listed with the bot's others.
const webChannel = "web"

// StartBot starts a conversation with the bot name in dir ("" for the default project).
func (sv *Server) StartBot(name, dir, msg, by string) (Session, error) {
	b, err := bots.Load(name)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	agent, model, effort, err := botModel(b)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return sv.newSessionIn(seat{bot: b.Name, channel: webChannel}, "", agent, model, effort, dir, msg, by, chatInstructions(b, ""))
}
