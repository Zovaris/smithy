package daemon

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// ServiceEnv is set in the environment of a daemon an installed service runs.
const ServiceEnv = "SMITHY_SERVICE"

// ServiceUsage is the text for `smithy daemon install|uninstall|status --help`.
const ServiceUsage = `usage: smithy daemon install [--system] [--port <n>] [--dry-run]
       smithy daemon uninstall [--system] [--dry-run]
       smithy daemon status
install runs the daemon as a service of this user that starts at login and restarts if it
crashes, in mode persistent: a launchd user agent on macOS, a systemd user unit on Linux
(--system: a system unit run as this user, needs root; a user unit only runs past logout with
loginctl enable-linger), a Task Scheduler ONLOGON task on Windows. Workers the daemon started
keep running when the service restarts. It records this shell's PATH, so the daemon finds the
same agent CLIs; run it again after a PATH change, or to restart the service. Logs go to
~/.smithy/daemon.log. A running background daemon is stopped first.
uninstall stops and removes the service. status prints whether it is installed and the running
daemon's mode, and in attached or linger mode when it exits.
--dry-run prints the file and the commands and changes nothing.`

const serviceLabel = "dev.smithy.daemon"

// service is one platform's service definition.
type service struct {
	goos, home, exe, path, log, user string
	// smithyHome is SMITHY_HOME at install, passed on when set.
	smithyHome string
	uid, port  int
	system     bool
}

// runService runs a service manager command; tests replace it.
var runService = func(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput() // #nosec G204 -- fixed service manager commands
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func currentService(system bool, port int) (service, error) {
	exe, err := os.Executable()
	if err != nil {
		return service{}, err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	home, _ := os.UserHomeDir()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	return service{goos: runtime.GOOS, home: home, exe: exe, path: os.Getenv("PATH"),
		log: filepath.Join(layout.Home(), "daemon.log"), user: user, smithyHome: os.Getenv("SMITHY_HOME"), uid: os.Getuid(), port: port, system: system}, nil
}

// args is the daemon command the service runs.
func (s service) args() []string {
	return []string{s.exe, "daemon", "--mode", "persistent", "--port", strconv.Itoa(s.port)}
}

// file is where the service definition goes; "" on Windows (Task Scheduler keeps it).
func (s service) file() string {
	switch s.goos {
	case "darwin":
		return filepath.Join(s.home, "Library", "LaunchAgents", serviceLabel+".plist")
	case "windows":
		return ""
	}
	if s.system {
		return "/etc/systemd/system/smithy.service"
	}
	return filepath.Join(s.home, ".config", "systemd", "user", "smithy.service")
}

// unit is the service definition's text.
func (s service) unit() string {
	switch s.goos {
	case "darwin":
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + serviceLabel + `</string>
	<key>ProgramArguments</key>
	<array>
`)
		for _, a := range s.args() {
			b.WriteString("\t\t<string>" + html.EscapeString(a) + "</string>\n")
		}
		b.WriteString(`	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key><string>` + html.EscapeString(s.path) + `</string>
		<key>` + ServiceEnv + `</key><string>1</string>
		<key>SMITHY_DAEMON_LOG</key><string>` + html.EscapeString(s.log) + `</string>
` + s.plistHome() + `	</dict>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>AbandonProcessGroup</key><true/>
	<key>StandardOutPath</key><string>` + html.EscapeString(s.log) + `</string>
	<key>StandardErrorPath</key><string>` + html.EscapeString(s.log) + `</string>
</dict>
</plist>
`)
		return b.String()
	case "windows":
		return ""
	}
	q := make([]string, 0, len(s.args()))
	for _, a := range s.args() {
		q = append(q, systemdQuote(a))
	}
	user, wanted := "", "default.target"
	if s.system {
		user, wanted = "User="+s.user+"\n", "multi-user.target"
	}
	return `[Unit]
Description=smithy daemon
After=network-online.target

[Service]
` + user + `ExecStart=` + strings.Join(q, " ") + `
Environment=` + systemdQuote("PATH="+s.path) + `
Environment=` + ServiceEnv + `=1
Environment=` + systemdQuote("SMITHY_DAEMON_LOG="+s.log) + `
` + s.unitHome() + `Restart=on-failure
RestartSec=5
KillMode=process
StandardOutput=append:` + s.log + `
StandardError=append:` + s.log + `

[Install]
WantedBy=` + wanted + "\n"
}

func systemdQuote(s string) string {
	if !strings.ContainsAny(s, " \t\"\\'") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func (s service) systemctl(args ...string) []string {
	if s.system {
		return append([]string{"systemctl"}, args...)
	}
	return append([]string{"systemctl", "--user"}, args...)
}

// loadCmds start the installed service; unloadCmds stop and remove it; restartCmds restart it.
func (s service) loadCmds() [][]string {
	switch s.goos {
	case "darwin":
		dom := "gui/" + strconv.Itoa(s.uid)
		return [][]string{{"launchctl", "bootout", dom + "/" + serviceLabel}, {"launchctl", "bootstrap", dom, s.file()}}
	case "windows":
		tr := `"` + s.exe + `" daemon --mode persistent --port ` + strconv.Itoa(s.port)
		return [][]string{{"schtasks", "/Create", "/F", "/TN", "smithy-daemon", "/SC", "ONLOGON", "/RL", "LIMITED", "/TR", tr}, {"schtasks", "/Run", "/TN", "smithy-daemon"}}
	}
	return [][]string{s.systemctl("daemon-reload"), s.systemctl("enable", "smithy.service"), s.systemctl("restart", "smithy.service")}
}

func (s service) unloadCmds() [][]string {
	switch s.goos {
	case "darwin":
		return [][]string{{"launchctl", "bootout", "gui/" + strconv.Itoa(s.uid) + "/" + serviceLabel}}
	case "windows":
		return [][]string{{"schtasks", "/End", "/TN", "smithy-daemon"}, {"schtasks", "/Delete", "/F", "/TN", "smithy-daemon"}}
	}
	return [][]string{s.systemctl("disable", "--now", "smithy.service")}
}

func (s service) restartCmds() [][]string {
	switch s.goos {
	case "darwin":
		return [][]string{{"launchctl", "kickstart", "-k", "gui/" + strconv.Itoa(s.uid) + "/" + serviceLabel}}
	case "windows":
		return [][]string{{"schtasks", "/End", "/TN", "smithy-daemon"}, {"schtasks", "/Run", "/TN", "smithy-daemon"}}
	}
	return [][]string{s.systemctl("restart", "smithy.service")}
}

// installed reports whether this service is set up.
func (s service) installed() bool {
	if s.goos == "windows" {
		return runService("schtasks", "/Query", "/TN", "smithy-daemon") == nil
	}
	_, err := os.Stat(s.file())
	return err == nil
}

// ServiceMain runs `smithy daemon install|uninstall|status`.
func ServiceMain(cmd string, args []string, out, errw io.Writer) int {
	system, dry := false, false
	port := -1
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help":
			fmt.Fprintln(out, ServiceUsage)
			return 0
		case "--system":
			system = true
		case "--dry-run":
			dry = true
		case "--port":
			if i+1 >= len(args) {
				fmt.Fprintln(errw, "smithy daemon "+cmd+": --port needs a value")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 || n > 65535 {
				fmt.Fprintln(errw, "smithy daemon "+cmd+": --port takes a port number")
				return 2
			}
			port = n
		default:
			fmt.Fprintf(errw, "smithy daemon %s: unknown argument %s\n%s\n", cmd, a, ServiceUsage)
			return 2
		}
	}
	if port < 0 {
		p, err := ConfigPort()
		if err != nil {
			fmt.Fprintln(errw, "smithy daemon "+cmd+":", err)
			return 2
		}
		port = p
	}
	s, err := currentService(system, port)
	if err != nil {
		fmt.Fprintln(errw, "smithy daemon "+cmd+":", err)
		return 1
	}
	if system && s.goos != "linux" {
		fmt.Fprintln(errw, "smithy daemon "+cmd+": --system is for Linux (systemd) only")
		return 2
	}
	switch cmd {
	case "install":
		return s.install(out, errw, dry)
	case "uninstall":
		return s.uninstall(out, errw, dry)
	}
	return s.status(out)
}

func (s service) run(out io.Writer, dry bool, cmds [][]string, ignoreFirst bool) error {
	for n, c := range cmds {
		if dry {
			fmt.Fprintln(out, "would run:", strings.Join(c, " "))
			continue
		}
		if err := runService(c[0], c[1:]...); err != nil && !(ignoreFirst && n == 0) {
			return err
		}
	}
	return nil
}

func (s service) install(out, errw io.Writer, dry bool) int {
	if f := s.file(); f != "" {
		if dry {
			fmt.Fprintf(out, "would write %s:\n%s", f, s.unit())
		} else {
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				fmt.Fprintln(errw, "smithy daemon install:", err)
				return 1
			}
			if err := os.WriteFile(f, []byte(s.unit()), 0o644); err != nil { // #nosec G306 -- service managers read it
				fmt.Fprintln(errw, "smithy daemon install:", err)
				return 1
			}
		}
	}
	if !dry {
		if i := Running(); i != nil {
			fmt.Fprintf(out, "stopping the running daemon (pid %d) so the service can take its port\n", i.PID)
			Stop(out, 10*time.Second)
		}
	}
	if err := s.run(out, dry, s.loadCmds(), s.goos == "darwin"); err != nil {
		fmt.Fprintln(errw, "smithy daemon install:", err)
		return 1
	}
	if dry {
		return 0
	}
	fmt.Fprintf(out, "smithy daemon service installed (%s), mode persistent on port %d; logs in %s\n", s.kind(), s.port, s.log)
	if s.goos == "linux" && !s.system {
		fmt.Fprintf(out, "to keep it running after you log out: loginctl enable-linger %s\n", s.user)
	}
	return 0
}

func (s service) uninstall(out, errw io.Writer, dry bool) int {
	if !dry && !s.installed() {
		fmt.Fprintln(out, "smithy daemon: no service installed")
		return 0
	}
	if err := s.run(out, dry, s.unloadCmds(), false); err != nil {
		fmt.Fprintln(errw, "smithy daemon uninstall:", err)
	}
	if f := s.file(); f != "" {
		if dry {
			fmt.Fprintln(out, "would remove", f)
			return 0
		}
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(errw, "smithy daemon uninstall:", err)
			return 1
		}
		if s.goos == "linux" {
			_ = runService(s.systemctl("daemon-reload")[0], s.systemctl("daemon-reload")[1:]...)
		}
	}
	if !dry {
		fmt.Fprintln(out, "smithy daemon service removed")
	}
	return 0
}

func (s service) kind() string {
	switch s.goos {
	case "darwin":
		return "launchd user agent " + s.file()
	case "windows":
		return "Task Scheduler task smithy-daemon, at logon"
	}
	if s.system {
		return "systemd system unit " + s.file()
	}
	return "systemd user unit " + s.file()
}

func (s service) status(out io.Writer) int {
	if s.installed() {
		fmt.Fprintln(out, "service: installed,", s.kind())
	} else {
		fmt.Fprintln(out, "service: not installed (smithy daemon install)")
	}
	i := Running()
	if i == nil {
		fmt.Fprintln(out, "daemon:  not running")
		return 0
	}
	fmt.Fprintf(out, "daemon:  pid %d, %s\n", i.PID, i.URL())
	st, err := fetchState(i)
	if err != nil {
		fmt.Fprintln(out, "mode:    "+modeLine(i.Mode, i.Linger))
		return 0
	}
	fmt.Fprintln(out, "mode:    "+modeLine(st.Mode, st.Linger))
	switch {
	case st.ExitAt != nil:
		fmt.Fprintf(out, "exits:   %s, unless a client connects\n", st.ExitAt.Local().Format("15:04:05"))
	case st.Working && (st.Mode == string(Attached) || st.Mode == string(Linger)):
		fmt.Fprintln(out, "exits:   after the running work ends and no client is connected")
	}
	return 0
}

func modeLine(mode, linger string) string {
	switch {
	case mode == "":
		return "unknown (an older daemon)"
	case mode == string(Linger) && linger != "":
		if d, err := time.ParseDuration(linger); err == nil {
			linger = ShortDur(d)
		}
		return "linger " + linger
	}
	return mode
}

// fetchState reads GET /v1/state from the local daemon.
func fetchState(i *Info) (State, error) {
	var st State
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		return st, err
	}
	req, _ := http.NewRequest("GET", i.URL()+"/v1/state", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return st, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return st, fmt.Errorf("state: %s", res.Status)
	}
	return st, json.NewDecoder(res.Body).Decode(&st)
}

// workingAPISessions counts the sessions working inside the local daemon (api: agents), which
// end when it restarts.
func workingAPISessions(i *Info) int {
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		return 0
	}
	req, _ := http.NewRequest("GET", i.URL()+"/v1/sessions", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	var l SessionList
	if json.NewDecoder(res.Body).Decode(&l) != nil {
		return 0
	}
	n := 0
	for _, s := range l.Sessions {
		if s.Status == "working" && strings.HasPrefix(s.Agent, "api:") {
			n++
		}
	}
	return n
}

// RestartAfterUpdate restarts an installed service so it runs the new binary, asking first when
// api: sessions work inside it (they would stop). Nothing happens with no service installed.
func RestartAfterUpdate(in io.Reader, out io.Writer) {
	port, err := ConfigPort()
	if err != nil {
		return
	}
	s, err := currentService(false, port)
	if err != nil {
		return
	}
	if !s.installed() && s.goos == "linux" {
		s.system = true
	}
	if !s.installed() {
		return
	}
	if i := Running(); i != nil {
		if n := workingAPISessions(i); n > 0 {
			fmt.Fprintf(out, "%d api: session(s) work inside the daemon and stop on restart; restart the service now? [y/N] ", n)
			line, _ := bufio.NewReader(in).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
				fmt.Fprintln(out, "the service keeps the old binary until it restarts: run smithy daemon install when they finish")
				return
			}
		}
	}
	if err := s.run(out, false, s.restartCmds(), false); err != nil {
		fmt.Fprintln(out, "smithy update: restarting the daemon service:", err)
		return
	}
	fmt.Fprintln(out, "restarted the smithy daemon service on the new binary")
}

func (s service) plistHome() string {
	if s.smithyHome == "" {
		return ""
	}
	return "\t\t<key>SMITHY_HOME</key><string>" + html.EscapeString(s.smithyHome) + "</string>\n"
}

func (s service) unitHome() string {
	if s.smithyHome == "" {
		return ""
	}
	return "Environment=" + systemdQuote("SMITHY_HOME="+s.smithyHome) + "\n"
}
