package chat

import (
	"fmt"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// isSecret reports the decision of a proxy ask: a call with a stored key waiting for a yes.
func isSecret(id string) bool { return strings.HasPrefix(id, events.SecretPrefix) }

// approveSecret approves the proxy ask of decision id on this machine the way smithy proxy approve
// does, never through the daemon's API, which takes no approval. agent is the variable that shows
// this program runs under an agent ("" it does not): then it approves nothing.
func approveSecret(id, agent string) error {
	if agent != "" {
		return fmt.Errorf("this shell belongs to an agent (%s is set): approve from a terminal of your own or a chat app", agent)
	}
	e, won, err := events.AnswerSecret(strings.TrimPrefix(id, events.SecretPrefix), true, "tui")
	switch {
	case err != nil:
		return err
	case !won:
		return fmt.Errorf("already closed: %s, %s", strings.TrimPrefix(e.Kind, "secret_"), e.Detail)
	}
	return nil
}
