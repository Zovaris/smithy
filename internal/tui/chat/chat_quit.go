package chat

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// workingIDs are the sessions in a turn (working or waiting on a question).
func (m chatView) workingIDs() []string {
	var ids []string
	for _, s := range m.sessions {
		if !s.archived && (s.state == "running" || s.state == "waiting") {
			ids = append(ids, s.id)
		}
	}
	return ids
}

// quitPrompt asks what quitting does to running work on an attached daemon.
func quitPrompt(n int) string {
	verb := "are"
	if n == 1 {
		verb = "is"
	}
	return fmt.Sprintf("%d session%s %s working: [k] keep going, daemon exits after  [s] stop and quit  [c] cancel", n, plural(n), verb)
}

// quitKey answers quitPrompt: k or enter quits and leaves the work running, s stops it first,
// c or esc stays.
func (m chatView) quitKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "k", "enter", "ctrl+c":
		return m.quit()
	case "s":
		ids, api := m.workingIDs(), m.sess
		m.quitting, m.quitAsk = true, false
		return m, tea.Sequence(func() tea.Msg {
			if api == nil {
				return nil
			}
			ctx, cancel := daemonCtx()
			defer cancel()
			for _, id := range ids {
				_ = api.StopSession(ctx, id)
			}
			return nil
		}, tea.Quit)
	case "c", "esc":
		m.quitAsk = false
		m.system("quit cancelled")
	}
	return m, nil
}

// quitNote is the line printed after the chat quits on a local background daemon: what the
// daemon does next under its mode.
func (m chatView) quitNote() string {
	n := m.keptWork
	switch m.daemonMode {
	case "attached":
		if n > 0 {
			if n == 1 {
				return "the daemon keeps running until the working session finishes, then exits"
			}
			return fmt.Sprintf("the daemon keeps running until the %d working sessions finish, then exits", n)
		}
		return "the daemon exits with this window (daemon.mode attached)"
	case "linger":
		if n > 0 {
			return fmt.Sprintf("the daemon keeps running (%d working); it exits %s after the last window closes, once the work ends", n, m.daemonLinger)
		}
		return "the daemon exits in " + m.daemonLinger + " unless you reconnect (smithy stop ends it now)"
	}
	if n > 0 {
		return fmt.Sprintf("the daemon keeps running in the background (%d working); smithy stop ends it", n)
	}
	return "the daemon keeps running in the background; smithy stop ends it"
}
