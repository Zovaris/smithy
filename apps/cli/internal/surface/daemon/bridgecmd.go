package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/bridge"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
)

// BridgeUsage is the text for `smithy bridge --help`.
const BridgeUsage = `usage: smithy bridge [--pair <name>]
What another machine runs here over ssh (smithy join ssh://user@host): starts the daemon if
needed, writes ` + bridge.Magic + ` and then copies stdin and stdout to and from the daemon's
loopback port. Nothing listens on the network; ssh already checked who you are.
  --pair   pairs a device named <name> (full access) and prints its token instead, once
You do not run it yourself; smithy pair list shows the devices, smithy pair revoke removes one.`

// BridgeEnv is what BridgeCmd reads and writes; zero fields take the real ones.
type BridgeEnv struct {
	In       io.Reader
	Out, Err io.Writer
	Running  func() *Info
	Start    func() (*Info, error)
	Token    func() (string, error) // the daemon token, to mint a pairing code
	ID       func() string
}

// BridgePaired is what `smithy bridge --pair` prints after the Magic line.
type BridgePaired struct {
	Token string `json:"token"`
	Name  string `json:"name"`
	ID    string `json:"id,omitempty"`
}

func (e *BridgeEnv) defaults() {
	if e.In == nil {
		e.In = os.Stdin
	}
	if e.Out == nil {
		e.Out = os.Stdout
	}
	if e.Err == nil {
		e.Err = os.Stderr
	}
	if e.Running == nil {
		e.Running = Running
	}
	if e.Start == nil {
		e.Start = func() (*Info, error) {
			port, err := ConfigPort()
			if err != nil {
				return nil, err
			}
			life, _, err := ConfigLifecycle()
			if err != nil {
				return nil, err
			}
			return StartBackground(port, life, nil)
		}
	}
	if e.Token == nil {
		e.Token = func() (string, error) { return LoadToken(TokenFile(), false) }
	}
	if e.ID == nil {
		e.ID = func() string { id, _ := LoadID(IDFile()); return id }
	}
}

// BridgeCmd runs `smithy bridge`.
func BridgeCmd(args []string, e BridgeEnv) int {
	e.defaults()
	pair := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-h" || args[i] == "--help":
			fmt.Fprintln(e.Out, BridgeUsage)
			return 0
		case args[i] == "--pair" && i+1 < len(args):
			pair, i = args[i+1], i+1
		default:
			fmt.Fprintln(e.Err, BridgeUsage)
			return 2
		}
	}
	fail := func(err error) int { fmt.Fprintln(e.Err, "smithy bridge:", err); return 1 }
	i, _, err := Ensure(e.Running, e.Start)
	if err != nil {
		return fail(fmt.Errorf("could not start the daemon: %w", err))
	}
	if pair != "" {
		p, err := bridgePair(context.Background(), i, pair, e)
		if err != nil {
			return fail(err)
		}
		b, _ := json.Marshal(p)
		fmt.Fprintf(e.Out, "%s\n%s\n", bridge.Magic, b)
		return 0
	}
	c, err := net.DialTimeout("tcp", i.Addr, 5*time.Second)
	if err != nil {
		return fail(err)
	}
	defer c.Close()
	if _, err := fmt.Fprintln(e.Out, bridge.Magic); err != nil {
		return 1
	}
	go func() {
		_, _ = io.Copy(c, e.In)
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	_, _ = io.Copy(e.Out, c)
	return 0
}

// bridgePair mints a code with the daemon token and redeems it at once, as `smithy pair` and
// `smithy join` would on this machine; a taken name becomes name-2, name-3...
func bridgePair(ctx context.Context, i *Info, name string, e BridgeEnv) (BridgePaired, error) {
	tok, err := e.Token()
	if err != nil {
		return BridgePaired{}, err
	}
	cl := &Client{Base: i.URL(), Token: tok}
	n := name
	for k := 2; ; k++ {
		code, err := cl.PairCode(ctx, ScopeRW)
		if err != nil {
			return BridgePaired{}, fmt.Errorf("pairing code: %w", err)
		}
		t, err := remote.Pair(ctx, i.URL(), code.Code, n)
		if err == nil {
			return BridgePaired{Token: t, Name: n, ID: e.ID()}, nil
		}
		if !strings.Contains(err.Error(), "already paired") || k > 9 {
			return BridgePaired{}, err
		}
		n = name + "-" + strconv.Itoa(k)
	}
}
