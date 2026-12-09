package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// tailnetFlags are smithy remote on --tailnet's options.
type tailnetFlags struct {
	api.TailnetStart
	keyFile string
}

func badRemoteArgs(e *RemoteEnv) int {
	w := e.Err
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintln(w, RemoteUsage)
	return 2
}

// authKey is the auth key from --auth-key-file, else TS_AUTHKEY, else none (a login URL).
func (f *tailnetFlags) authKey() (string, error) {
	if f.keyFile == "" {
		return strings.TrimSpace(os.Getenv("TS_AUTHKEY")), nil
	}
	b, err := os.ReadFile(f.keyFile)
	if err != nil {
		return "", err
	}
	k := strings.TrimSpace(string(b))
	if k == "" {
		return "", fmt.Errorf("%s is empty", f.keyFile)
	}
	return k, nil
}

func tailnetOn(ctx context.Context, e *RemoteEnv, f *tailnetFlags) int {
	fail := func(err error) int { fmt.Fprintln(e.Err, "smithy remote:", err); return 1 }
	if err := CheckTailnetStart(f.TailnetStart); err != nil {
		return fail(err)
	}
	key, err := f.authKey()
	if err != nil {
		return fail(fmt.Errorf("auth key: %w", err))
	}
	name := f.Name
	if name == "" {
		name = "smithy-" + shortHost(e.Host)
	}
	how := "it prints a login URL to open once"
	if key != "" {
		how = "it logs in with your auth key (used once, not saved)"
	}
	if !e.Ask(fmt.Sprintf("join your tailnet as a new device %q from the smithy daemon (embedded node, keys in %s; %s)?", name, TailnetDir(), how)) {
		return fail(errors.New("not joined"))
	}
	for k, v := range map[string]string{
		"remote.tailnet":             "on",
		"remote.tailnet_name":        f.Name,
		"remote.tailnet_tags":        strings.Join(f.Tags, ","),
		"remote.tailnet_ephemeral":   fmt.Sprint(f.Ephemeral),
		"remote.tailnet_control_url": f.ControlURL,
	} {
		if err := e.Set(k, v); err != nil {
			return fail(err)
		}
	}
	i, fresh, err := Ensure(e.Running, e.Start)
	if err != nil {
		return fail(fmt.Errorf("could not start the daemon: %w", err))
	}
	if fresh {
		fmt.Fprintf(e.Out, "started the smithy daemon in the background (pid %d, %s); it keeps running until smithy stop\n", i.PID, i.Addr)
	}
	o := f.TailnetStart
	o.Name, o.AuthKey = name, key
	st, err := e.Node(ctx, i, "POST", &o)
	if err != nil {
		return fail(err)
	}
	shown := ""
	deadline := time.Now().Add(e.Wait)
	for !(st.State == "Running" && st.Serving && st.DNSName != "") {
		if st.State == "failed" {
			return fail(fmt.Errorf("embedded tailnet node: %s", st.Error))
		}
		if st.AuthURL != "" && st.AuthURL != shown {
			fmt.Fprintf(e.Out, "\nopen this URL to add %q to your tailnet:\n\n  %s\n\n", name, st.AuthURL)
			shown = st.AuthURL
		}
		if time.Now().After(deadline) {
			return fail(fmt.Errorf("the node is still %s; smithy remote status --tailnet shows it, the daemon log says more", st.State))
		}
		time.Sleep(e.Poll)
		if st, err = e.Node(ctx, i, "GET", nil); err != nil {
			return fail(err)
		}
	}
	base := "https://" + st.DNSName
	fmt.Fprintf(e.Out, "serving %s from the embedded tailnet node\n", base)
	return e.invite(ctx, i, base, st.Login, shortHost(st.DNSName, e.Host))
}

func tailnetStatus(ctx context.Context, e *RemoteEnv) int {
	i := e.Running()
	if i == nil {
		fmt.Fprintf(e.Out, "tailnet node: daemon not running (remote.tailnet %s)\n", e.Get("remote.tailnet"))
		return 0
	}
	st, err := e.Node(ctx, i, "GET", nil)
	if err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	line := "tailnet node: " + st.State
	if st.DNSName != "" {
		line += " as " + st.DNSName
	}
	if st.Login != "" {
		line += " (" + st.Login + ")"
	} else if st.Tagged {
		line += " (tagged)"
	}
	if st.Serving {
		line += ", serving HTTPS"
	}
	fmt.Fprintln(e.Out, line)
	if st.AuthURL != "" {
		fmt.Fprintln(e.Out, "login: "+st.AuthURL)
	}
	if st.Error != "" {
		fmt.Fprintln(e.Out, "error: "+st.Error)
	}
	fmt.Fprintf(e.Out, "daemon.allow: %s\n", orDash(e.Get("daemon.allow")))
	return 0
}

func tailnetOff(ctx context.Context, e *RemoteEnv) int {
	if !e.Ask("stop the embedded tailnet node? (its keys stay in " + TailnetDir() + "; paired devices stay)") {
		return 1
	}
	if err := e.Set("remote.tailnet", "off"); err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	if i := e.Running(); i != nil {
		if _, err := e.Node(ctx, i, "DELETE", nil); err != nil {
			fmt.Fprintln(e.Err, "smithy remote:", err)
			return 1
		}
	}
	fmt.Fprintln(e.Out, "stopped the embedded tailnet node; paired devices keep their tokens until smithy pair revoke")
	return 0
}
