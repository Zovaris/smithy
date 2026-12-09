package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TendUsage is the text for `smithy tend --help`.
const TendUsage = `usage: smithy tend [off|watch|fix]
Sets tend.daemon, how the daemon tends warden batch PRs (user settings; default off):
  off    the daemon does not look at batch PRs
  watch  it shows their state only
  fix    it starts one tend session (auto profile) for red CI, a conflict or review threads; never merges
With no argument it prints the mode. A running daemon picks the change up on its next tick.`

// TendMain is `smithy tend`.
func TendMain(args []string) int {
	if len(args) == 0 {
		fmt.Println("tend", TendMode())
		return 0
	}
	if len(args) != 1 || !validTend(args[0]) {
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			fmt.Println(TendUsage)
			return 0
		}
		fmt.Fprintln(os.Stderr, TendUsage)
		return 2
	}
	if err := SetTendMode(args[0]); err != nil {
		fmt.Fprintln(os.Stderr, "smithy tend:", text.Clean(err.Error()))
		return 1
	}
	fmt.Println("tend", args[0])
	return 0
}

func validTend(m string) bool { return m == "off" || m == "watch" || m == "fix" }

// SetTendMode writes tend.daemon to the user settings.
func SetTendMode(m string) error {
	if !validTend(m) {
		return fmt.Errorf("tend mode must be off, watch or fix")
	}
	_, _, _, err := config.Apply(false, "tend.daemon", m)
	return err
}

// tailscaleServe is `tailscale serve status --json`; tests replace it.
var tailscaleServe = func(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "tailscale", "serve", "status", "--json").Output()
}

// tailscaleFor reports whether tailscale serve proxies to port, and its URL.
func tailscaleFor(port int) api.ServiceTailscale {
	if port == 0 {
		return api.ServiceTailscale{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := tailscaleServe(ctx)
	if err != nil {
		return api.ServiceTailscale{}
	}
	var st struct {
		Web map[string]struct {
			Handlers map[string]struct{ Proxy string }
		}
	}
	if json.Unmarshal(out, &st) != nil {
		return api.ServiceTailscale{}
	}
	suffix := ":" + strconv.Itoa(port)
	for host, web := range st.Web {
		for _, h := range web.Handlers {
			if strings.HasSuffix(strings.TrimRight(h.Proxy, "/"), suffix) {
				return api.ServiceTailscale{Serving: true, URL: "https://" + strings.TrimSuffix(host, ":443")}
			}
		}
	}
	return api.ServiceTailscale{}
}

func autoService() api.ServiceAuto {
	a := api.ServiceAuto{Enabled: auto.Enabled(), Sources: []string{}}
	s, _ := auto.LoadSettings()
	if s.Sources != nil {
		a.Sources = s.Sources
	}
	a.MaxPerDay, a.Hours = s.MaxPerDay, s.Hours
	if hb, err := auto.ReadServe(); err == nil && hb != nil && hb.SessionRunning() {
		a.Running = 1
	}
	return a
}

func hasSecret(key string) bool {
	v, _, _ := authstore.Get(key)
	return v != ""
}

func services(d api.ServiceDaemon, prs int) api.Services {
	return api.Services{
		Daemon:    d,
		Auto:      autoService(),
		Tend:      api.ServiceTend{Mode: TendMode(), PRs: prs},
		Tailscale: tailscaleFor(d.Port),
		Webhooks:  api.ServiceWebhooks{GitHub: hasSecret(GitHubHookKey), Linear: hasSecret(LinearHookKey)},
	}
}

func portOf(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}

// LocalServices is the services as this machine's files show them, daemon or not.
func LocalServices() api.Services {
	var d api.ServiceDaemon
	if i := Running(); i != nil {
		d = api.ServiceDaemon{PID: i.PID, Port: portOf(i.Addr)}
	}
	prs := 0
	if TendMode() != "off" {
		prs = len(TendSources())
	}
	return services(d, prs)
}

// PrintServices writes one line per service.
func PrintServices(w io.Writer, s api.Services) {
	onOff := map[bool]string{true: "on", false: "off"}
	if s.Daemon.PID == 0 {
		fmt.Fprintln(w, "daemon     stopped")
	} else {
		fmt.Fprintf(w, "daemon     running pid %d port %d\n", s.Daemon.PID, s.Daemon.Port)
	}
	hours := s.Auto.Hours
	if hours == "" {
		hours = "any time"
	}
	fmt.Fprintf(w, "auto       %s (sources %s, max %d/day, hours %s, running %d; smithy auto on|off)\n",
		onOff[s.Auto.Enabled], strings.Join(s.Auto.Sources, ","), s.Auto.MaxPerDay, hours, s.Auto.Running)
	fmt.Fprintf(w, "tend       %s (%d PRs; smithy tend off|watch|fix)\n", s.Tend.Mode, s.Tend.PRs)
	if s.Tailscale.Serving {
		fmt.Fprintln(w, "tailscale  serving", s.Tailscale.URL)
	} else {
		fmt.Fprintln(w, "tailscale  not serving")
	}
	fmt.Fprintf(w, "webhooks   github %s, linear %s\n", onOff[s.Webhooks.GitHub], onOff[s.Webhooks.Linear])
}

func (sv *Server) servicesNow(r *http.Request) api.Services {
	d := api.ServiceDaemon{PID: os.Getpid()}
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		d.Port = portOf(a.String())
	}
	if i := Running(); i != nil && i.PID == d.PID {
		d.Port = portOf(i.Addr)
	}
	prs := 0
	if sv.Tend != nil {
		prs = len(sv.Tend.List())
	}
	return services(d, prs)
}

func (sv *Server) getServices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, sv.servicesNow(r))
}

func (sv *Server) putAuto(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !readBody(w, r, &req, `{"enabled":true|false}`) {
		return
	}
	if req.Enabled == nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"enabled":true|false}`})
		return
	}
	if err := auto.SetEnabled(*req.Enabled); err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, autoService())
}

func (sv *Server) putTend(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if !readBody(w, r, &req, `{"mode":"off|watch|fix"}`) {
		return
	}
	if !validTend(req.Mode) {
		writeJSON(w, 400, map[string]string{"error": "mode must be off, watch or fix"})
		return
	}
	if err := SetTendMode(req.Mode); err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	if sv.Tend != nil {
		sv.Tend.Kick()
	}
	writeJSON(w, 200, sv.servicesNow(r).Tend)
}
