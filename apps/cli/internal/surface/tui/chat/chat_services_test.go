package chat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/charmbracelet/x/ansi"
)

// fakeServicesDaemon serves /v1/services, PUT /v1/auto and PUT /v1/tend, or 404s them when old.
type fakeServicesDaemon struct {
	mu   sync.Mutex
	old  bool
	auto bool
	tend string
	set  map[string]string
}

func (f *fakeServicesDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/v1/services" && !f.old:
		var s api.Services
		s.Auto.Enabled, s.Tend.Mode, s.Tend.PRs = f.auto, f.tend, 2
		_ = json.NewEncoder(w).Encode(s)
	case r.URL.Path == "/v1/auto" && r.Method == "PUT" && !f.old:
		var b struct{ Enabled bool }
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.auto = b.Enabled
	case r.URL.Path == "/v1/tend" && r.Method == "PUT" && !f.old:
		var b struct{ Mode string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.tend = b.Mode
	case r.URL.Path == "/v1/tend" && r.Method == "GET":
		_ = json.NewEncoder(w).Encode(api.TendList{Mode: f.tend})
	case strings.HasPrefix(r.URL.Path, "/v1/settings/") && r.Method == "PUT":
		var b struct{ Value string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.set[strings.TrimPrefix(r.URL.Path, "/v1/settings/")] = b.Value
		if r.URL.Path == "/v1/settings/auto.enabled" {
			f.auto = b.Value == "true"
		}
		if r.URL.Path == "/v1/settings/tend.daemon" {
			f.tend = b.Value
		}
	default:
		http.NotFound(w, r)
	}
}

func servicesChat(t *testing.T, f *fakeServicesDaemon) chatView {
	t.Helper()
	f.set = map[string]string{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.cfg = &api.Client{Base: srv.URL}
	return run(m, m.loadServices())
}

func TestHeaderShowsAutoAndTendFromServices(t *testing.T) {
	t.Parallel()
	m := servicesChat(t, &fakeServicesDaemon{tend: "off"})
	if h := strings.Join(m.header(160), ""); !strings.Contains(h, "auto off") || !strings.Contains(h, "tend off · 2 PRs") {
		t.Fatalf("header lacks auto and tend: %q", h)
	}
	if s := screen(m); !strings.Contains(s, "auto") || !strings.Contains(s, "u switches") || !strings.Contains(s, "t switches") {
		t.Fatalf("home panel lacks the switches:\n%s", s)
	}
}

func TestHomeKeysSwitchAutoAndTendLive(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{tend: "off"}
	m := servicesChat(t, f)
	m = cpress(typeIn(m, "u"), ckey("enter"))
	m = cpress(typeIn(m, "t"), ckey("enter"))
	f.mu.Lock()
	auto, tend := f.auto, f.tend
	f.mu.Unlock()
	if !auto || tend != "watch" {
		t.Fatalf("daemon got auto=%v tend=%q, want true and watch", auto, tend)
	}
	if h := strings.Join(m.header(160), ""); !strings.Contains(h, "auto on") || !strings.Contains(h, "tend watch") {
		t.Fatalf("header did not follow: %q", h)
	}
}

func TestConfigSwitchesAutoLive(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{tend: "off"}
	m := servicesChat(t, f)
	row := api.SettingRow{Key: "auto.enabled", Value: "false"}
	n, cmd := m.applySetting(row, "true")
	run(n.(chatView), cmd)
	n, cmd = m.applySetting(api.SettingRow{Key: "tend.daemon", Value: "off"}, "fix")
	run(n.(chatView), cmd)
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.auto || f.tend != "fix" || f.set["tend.daemon"] != "" || f.set["auto.enabled"] != "" {
		t.Fatalf("want PUTs to /v1/auto and /v1/tend, got auto=%v tend=%q set=%v", f.auto, f.tend, f.set)
	}
}

func TestOldDaemonFallsBackToTendSetting(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{old: true, tend: "fix"}
	m := servicesChat(t, f)
	h := strings.Join(m.header(160), "")
	if strings.Contains(h, "auto") || !strings.Contains(h, "tend fix") {
		t.Fatalf("old daemon header: %q", h)
	}
	m = cpress(typeIn(m, "t"), ckey("enter"))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.set["tend.daemon"] != "off" {
		t.Fatalf("fallback did not write tend.daemon: %v", f.set)
	}
	if h := strings.Join(m.header(160), ""); !strings.Contains(h, "tend off") {
		t.Fatalf("header did not follow the fallback switch: %q", h)
	}
}

func prLinks(urls ...string) api.SessionLinks {
	var l api.SessionLinks
	for _, u := range urls {
		l.PRs = append(l.PRs, ghx.PRLink{URL: u})
	}
	return l
}

func TestTendOfferAsksOnceAndRemembersNo(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{tend: "off"}
	m := servicesChat(t, f)
	prev := prLinks()
	m.maybeOfferTend(gainedPR(&prev, prLinks("https://github.com/o/r/pull/1")))
	if !strings.Contains(screen(m), "set tend to fix") {
		t.Fatalf("no offer line:\n%s", screen(m))
	}
	m = cpress(typeIn(m, "n"), ckey("enter"))
	if m.tendOffer || strings.Contains(screen(m), "set tend to fix") {
		t.Fatal("offer still shows after no")
	}
	f.mu.Lock()
	saved := f.set["tend.offered"]
	f.mu.Unlock()
	if saved != "true" {
		t.Fatalf("no was not remembered: %v", f.set)
	}
	m.tendOffered = false
	m.palSet = []api.SettingRow{{Key: "tend.offered", Value: "true"}}
	m.maybeOfferTend(true)
	if m.tendOffer {
		t.Fatal("asked again after a no")
	}
}

func TestTendOfferYesSetsFix(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{tend: "off"}
	m := servicesChat(t, f)
	m.maybeOfferTend(true)
	m = cpress(typeIn(m, "y"), ckey("enter"))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tend != "fix" || m.tendMode != "fix" {
		t.Fatalf("yes did not set fix: daemon %q chat %q", f.tend, m.tendMode)
	}
	if !gainedPR(nil, prLinks("x")) || gainedPR(&api.SessionLinks{PRs: prLinks("x").PRs}, prLinks("x")) {
		t.Fatal("gainedPR: a first PR counts, a known one does not")
	}
}

func TestAutoChipOpensPanelThatSwitchesAuto(t *testing.T) {
	t.Parallel()
	f := &fakeServicesDaemon{tend: "off"}
	m := servicesChat(t, f)
	line := strings.Split(ansi.Strip(m.View().Content), "\n")[0]
	i := strings.LastIndex(line, "auto off")
	if i < 0 {
		t.Fatalf("no auto chip: %q", line)
	}
	n, cmd, ok := m.chipClick(ansi.StringWidth(line[:i])+1, 0)
	if !ok || cmd == nil {
		t.Fatal("auto chip click did nothing")
	}
	m = run(n.(chatView), cmd)
	if m.info.set == nil || m.info.set.key != "auto.enabled" || m.info.title != "Auto" {
		t.Fatalf("auto chip opened %+v", m.info)
	}
	p := *m.info.set
	p.sel = slices.Index(p.opts, "on")
	run(m, m.saveSetting(p))
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.auto {
		t.Fatal("saving the auto panel did not switch auto on")
	}
}
