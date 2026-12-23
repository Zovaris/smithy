package daemon

import (
	"cmp"
	"encoding/binary"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
)

// offHostText answers a request to the container port that did not come from the Docker host.
const offHostText = `this port is plain HTTP, so it serves only the Docker host itself, at http://127.0.0.1:<port>; over a network the daemon token would travel unencrypted. From another machine: ssh -L 7477:127.0.0.1:<port> <docker host>, or smithy remote on --tailnet in the container. A TLS proxy goes in daemon.trusted_proxies. See deploy/docker/README.md, "From another machine"`

// fromDockerHost reports whether a request to the container port stayed on the Docker host, where
// plain HTTP crosses no network. Two checks, because the daemon cannot see on which address the port
// is published:
//   - the Host is loopback. A client that dialed the host by name or LAN address fails here;
//   - the peer is loopback, the container's default gateway (what Docker shows for the host's own
//     127.0.0.1) or a proxy the owner listed. On Linux a peer on the network keeps its own address
//     and fails here, also with --network host. Where Docker runs in a VM or rootless, every peer
//     shows as the gateway and only the Host tells.
func (sv *Server) fromDockerHost(r *http.Request) bool {
	if loopback, _ := hostKind(r); !loopback {
		return false
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() ||
		slices.ContainsFunc(sv.TrustedProxies, func(n *net.IPNet) bool { return n.Contains(ip) }) ||
		slices.ContainsFunc(defaultGateways(cmp.Or(sv.routeFile, "/proc/net/route")), ip.Equal)
}

// defaultGateways are the IPv4 default gateways in a Linux route table; none when there is no such
// file. It is read per request: docker network connect can change it while the daemon runs.
func defaultGateways(file string) []net.IP {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l) // Iface Destination Gateway Flags RefCnt Use Metric Mask ...
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		// The kernel prints the address as a number in the machine's own byte order.
		if n, err := strconv.ParseUint(f[2], 16, 32); err == nil && n != 0 {
			ip := make(net.IP, net.IPv4len)
			binary.NativeEndian.PutUint32(ip, uint32(n))
			out = append(out, ip)
		}
	}
	return out
}
