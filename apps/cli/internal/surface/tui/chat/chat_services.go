package chat

import (
	"cmp"
	"context"
	"errors"
	"image/color"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// servicesAPI is the daemon's services endpoints; *api.Client is one. An older daemon answers
// them with api.ErrNotFound and the chat falls back to /v1/tend and the tend.daemon setting.
type servicesAPI interface {
	Services(ctx context.Context) (api.Services, error)
	SetAuto(ctx context.Context, on bool) (api.ServiceAuto, error)
	SetTend(ctx context.Context, mode string) (api.ServiceTend, error)
}

// servicesMsg is a fresh read of the daemon's auto and tend state.
type servicesMsg struct{ s api.Services }

// tendModes are the tend modes in the order a switch cycles them.
var tendModes = []string{"off", "watch", "fix"}

// loadServices reads auto and tend for the header and home: /v1/services, else /v1/tend.
func (m chatView) loadServices() tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	cfg := m.cfg
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if sa, ok := cfg.(servicesAPI); ok {
			if s, err := sa.Services(ctx); err == nil {
				return servicesMsg{s: s}
			}
		}
		l, err := cfg.Tend(ctx)
		if err != nil {
			return nil
		}
		return tendStateMsg{l: l}
	}
}

// putTend sets the tend mode live through PUT /v1/tend, else through the tend.daemon setting.
func putTend(ctx context.Context, cfg settingsAPI, mode string) error {
	if sa, ok := cfg.(servicesAPI); ok {
		if _, err := sa.SetTend(ctx, mode); !errors.Is(err, api.ErrNotFound) {
			return err
		}
	}
	return cfg.SetSetting(ctx, "tend.daemon", mode)
}

// setAuto switches auto on or off live; the header shows the new state at once.
func (m chatView) setAuto(on bool) (chatView, tea.Cmd) {
	sa, ok := m.cfg.(servicesAPI)
	if !ok || !m.autoKnown {
		m.status("auto needs a daemon with /v1/services")
		return m, nil
	}
	m.autoOn = on
	for j := range m.palSet {
		if m.palSet[j].Key == "auto.enabled" {
			m.palSet[j].Value = map[bool]string{true: "true", false: "false"}[on]
		}
	}
	v := m.autoWord()
	m.status("auto " + v)
	reload := m.loadServices()
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if _, err := sa.SetAuto(ctx, on); err != nil {
			return sessionErrMsg{what: "switching auto " + v, err: err}
		}
		return reload()
	}
}

// setTend switches the tend mode live; the header shows the new mode at once.
func (m chatView) setTend(mode string) (chatView, tea.Cmd) {
	if m.cfg == nil {
		m.status("tend needs a daemon this chat can reach")
		return m, nil
	}
	m.tendMode = mode
	for j := range m.palSet {
		if m.palSet[j].Key == "tend.daemon" {
			m.palSet[j].Value = mode
		}
	}
	m.status("tend " + mode)
	cfg, reload := m.cfg, m.loadServices()
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if err := putTend(ctx, cfg, mode); err != nil {
			return sessionErrMsg{what: "switching tend to " + mode, err: err}
		}
		return reload()
	}
}

// nextTend is the mode after the current one: off, watch, fix, off.
func (m chatView) nextTend() string {
	i := slices.Index(tendModes, m.tendMode)
	return tendModes[(i+1)%len(tendModes)]
}

// autoTag is the header's auto state, "" until a daemon with /v1/services answers.
func (m chatView) autoTag() string {
	if !m.autoKnown {
		return ""
	}
	return "auto " + m.autoWord()
}

// tendOfferText is the one line that offers tend fix when a session opened a PR while tend is off.
const tendOfferText = "a session opened a PR and tend is off: set tend to fix so the daemon keeps it green? y + enter yes · n + enter no"

// gainedPR says whether l names a PR prev (nil before the first read) did not: a session just opened one.
func gainedPR(prev *api.SessionLinks, l api.SessionLinks) bool {
	for _, p := range l.PRs {
		if prev == nil || !slices.ContainsFunc(prev.PRs, func(o ghx.PRLink) bool { return o.URL == p.URL }) {
			return true
		}
	}
	return false
}

// maybeOfferTend raises the tend offer when a session gained a PR while tend is off: once per
// chat, and never once tend.offered is true (the TUI or the web had an answer).
func (m *chatView) maybeOfferTend(gained bool) {
	if !gained || m.tendOffer || m.tendOffered || m.tendMode != "off" {
		return
	}
	for _, r := range m.palSet {
		if r.Key == "tend.offered" && cmp.Or(r.Value, r.Default) == "true" {
			return
		}
	}
	m.tendOffer, m.tendOffered = true, true
}

// answerOffer takes y or n to the tend offer: yes sets tend to fix; either answer sets
// tend.offered in the user settings so neither front end offers it again.
func (m chatView) answerOffer(yes bool) (chatView, tea.Cmd) {
	m.tendOffer = false
	m.input.SetValue("")
	for j := range m.palSet {
		if m.palSet[j].Key == "tend.offered" {
			m.palSet[j].Value = "true"
		}
	}
	var cmd tea.Cmd
	if yes {
		m, cmd = m.setTend("fix")
	} else {
		m.status("tend stays off; smithy will not offer it again (tend.offered)")
	}
	if m.cfg == nil {
		return m, cmd
	}
	cfg := m.cfg
	return m, tea.Batch(cmd, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if err := cfg.SetSetting(ctx, "tend.offered", "true"); err != nil {
			return sessionErrMsg{what: "saving tend.offered", err: err}
		}
		return nil
	})
}

// offerFresh is how old a links event may be to raise the offer: a replayed one is not news.
const offerFresh = 10 * time.Minute

// autoWord is auto's state as home shows it.
func (m chatView) autoWord() string {
	return shownValue(map[bool]string{true: "true", false: "false"}[m.autoOn])
}

// switchTone is a switch's color on home: info when on, dim when off.
func (m chatView) switchTone(on bool) color.Color {
	if on {
		return m.th.Info
	}
	return m.th.Muted
}
