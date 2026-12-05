package daemon

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Zovaris/smithy/internal/config"
)

// PairUsage is the text for `smithy pair --help`.
const PairUsage = `usage: smithy pair [--ro | list | revoke <name|id>]
Makes a one-time code (5 minutes, one use) another machine trades for its own device token:
  there: smithy servers add <name> <url>, passing the code with its code flag
The url is this daemon's daemon.listen address, a Tailscale IP, or its tailscale serve URL.
The device gets full access (rw: browse the disk, add projects, run sessions) unless:
  --ro     the device may only read
  list     the paired devices: id, scope, last seen and from where
  revoke   forget a device by name or id; its token stops working at once and its open
           live connections close`

// PairCmd runs `smithy pair` against the local daemon.
func PairCmd(args []string, out, errw io.Writer) int {
	p := &Pairing{File: DevicesFile()}
	fail := func(err error) int { fmt.Fprintln(errw, "smithy pair:", err); return 1 }
	scope := ScopeRW
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help":
			fmt.Fprintln(out, PairUsage)
			return 0
		case "--ro":
			if len(args) != 1 {
				fmt.Fprintln(errw, PairUsage)
				return 2
			}
			scope = ScopeRO
		case "list":
			ds, err := p.Devices()
			if err != nil {
				return fail(err)
			}
			if len(ds) == 0 {
				fmt.Fprintln(out, "no paired devices")
			}
			for _, d := range ds {
				seen := "never seen"
				if !d.LastSeen.IsZero() {
					seen = "seen " + d.LastSeen.Local().Format("2006-01-02 15:04")
					if d.LastAddr != "" {
						seen += " from " + d.LastAddr
					}
				}
				fmt.Fprintf(out, "%-8s %-20s %s  paired %s  %s\n", d.ID, d.Name, d.Scope, d.Created.Local().Format("2006-01-02 15:04"), seen)
			}
			return 0
		case "revoke":
			if len(args) != 2 {
				fmt.Fprintln(errw, "smithy pair revoke <name|id>")
				return 2
			}
			d, err := p.Revoke(args[1])
			if err != nil {
				return fail(err)
			}
			fmt.Fprintln(out, "revoked", d.Name, "("+d.ID+")")
			return 0
		default:
			fmt.Fprintln(errw, PairUsage)
			return 2
		}
	}
	i := Running()
	if i == nil {
		return fail(fmt.Errorf("no daemon running; start one with smithy daemon --bg"))
	}
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := (&Client{Base: i.URL(), Token: tok}).PairCode(ctx, scope)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(out, "pairing code: %s  (%s, one use, until %s)\n", b.Code, scope, b.Expires.Local().Format("15:04:05"))
	url := "http://<this machine's address>:<port>"
	if l := config.Get("daemon.listen", ""); l != "" {
		url = "http://" + l
	} else {
		fmt.Fprintln(out, "note: daemon.listen is empty, so other machines cannot reach this daemon directly;\n      smithy config set daemon.listen <tailscale ip>:7478, then smithy stop and smithy")
	}
	fmt.Fprintf(out, "on the other machine: smithy servers add <name> %s --code %s\n", url, b.Code)
	return 0
}
