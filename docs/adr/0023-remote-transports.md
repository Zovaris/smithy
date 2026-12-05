# 0023 · Remote transports and the embedded tailnet node

- Status: accepted
- Date: 2026-12-04

## Context and Problem Statement

Reaching a daemon from another machine takes about six manual steps today: `tailscale serve`,
`daemon.allow`, `daemon.listen`, a restart, `servers add` and `servers use`. It works only with a
system Tailscale. Users without Tailscale (on a VPS, a NAS or in a container) have no way in, and
neither do users who only have SSH. The daemon serves plain HTTP and never creates certificates.
Every front uses the single credential from
[0022](0022-one-device-credential-for-remote-access.md). The research is in TK-163 (transports,
tailscale, cloudflare).

## Decision Outcome

Four transports sit behind one pair of commands. On the server, `smithy remote on [--tailscale |
--tailnet | --ssh | --cloudflare | --public <host>]`, with `remote status` and `remote off`. On the
client, `smithy join <string>`. `join` takes one join string: a URL plus a pairing code, or
`ssh://user@host`. It pairs, saves the server and makes it the default. With no flag, `remote on`
uses system Tailscale when it is running. Otherwise it asks which transport to use and never picks
one without asking.

- **System Tailscale (the default).** `remote on` checks that Tailscale is installed, running and
  logged in. On macOS and Windows it also finds the Tailscale CLI when it is not on PATH. It shows
  the exact `tailscale serve --bg <port>` command and runs it only after the user says yes. TLS
  comes from the `*.ts.net` certificate. No new dependency.
- **Embedded tailnet node, opt-in (`--tailnet`).** This is for hosts without a system Tailscale.
  The one binary links `tailscale.com/tsnet` (BSD-3-Clause), and the node never starts unless the
  user passes `--tailnet`.
  - State goes in `~/.smithy/tsnet/`, mode 0700, because it holds the node keys.
  - The node logs in through a printed URL, or with an auth key from a file or `TS_AUTHKEY`.
  - It serves over the tailnet with `ListenTLS` and identifies peers with `WhoIs`.
  - Flags: `--name`, `--tag`, `--ephemeral` and `--control-url` (Headscale, best effort).
  - It runs on the server side only. Clients use their operating system's network.

  This is an exception to the standard-library rule, like ADRs 0009, 0012 and 0013. The measured
  cost is +9.3 MB (+15%) and +331 linked packages. There is no build tag: it stays in the one
  build and the one asset per platform (ADRs 0014, 0015, 0020).
- **SSH.** The client runs the user's own `ssh`, so `~/.ssh/config`, ProxyJump, SSH agents and
  hardware keys all work. On the host it runs `smithy bridge`. The bridge starts the daemon if
  needed, writes a `SMITHY-BRIDGE/1` line, then copies stdio to and from the daemon's loopback
  port. The client sends its HTTP through that pipe, so REST and the live channel work unchanged.
  On the first join the client mints a device token over the same SSH session, because SSH has
  already authenticated the OS user. No listening port, no pairing code and no dependency. SSH is
  for the CLI, the TUI and the desktop app only.
- **Cloudflare quick tunnel, with consent (`--cloudflare`).**
  - Before it starts, `remote on --cloudflare` tells the user the URL is temporary and public,
    and that Cloudflare says quick tunnels are for testing.
  - It runs `cloudflared` as a child process with `--no-autoupdate`.
  - It uses `cloudflared` from PATH or `SMITHY_CLOUDFLARED`. If neither exists, it asks before
    downloading the version pinned in the smithy binary to `~/.smithy/bin`, and checks the pinned
    sha256 before marking the file executable. Each smithy release updates the pin.
  - smithy never logs in to Cloudflare or creates accounts.
  - The tunnel stops with the daemon, and the hostname changes every time it starts.
- **Recipes, not code.** The docs describe two setups that smithy does not run: a Cloudflare
  named tunnel (with Access service tokens sent as headers on the saved server) and a Caddy
  reverse proxy. Both use `--public <host>`, `daemon.hosts` and `daemon.trusted_proxies`.
- **No smithy relay for now.** A hosted relay needs end-to-end encryption, abuse handling, uptime
  and money, and there is no budget to host one. Reconsider only with a design users can host
  themselves.
- **Also left out:**
  - Tailscale Funnel: it would expose a daemon that runs agents to the whole internet.
  - ngrok: it needs an account and has tight free-plan limits.
  - frp and bore: each needs a public server the user runs.
  - Raw WireGuard: key and address management is the problem Tailscale already solves.
  - iroh: no Go support.
  - libp2p: a heavier dependency tree than tsnet.

### Considered and rejected

- **tsnet behind a build tag or as a second binary.** Either breaks one build and one asset per
  platform, to save 9 MB.
- **tsnet by default.** An embedded node would join the user's tailnet without being asked, which
  goes against "the user decides".
- **`golang.org/x/crypto/ssh` instead of running `ssh`.** It ignores `ssh_config`, and smithy
  would have to build the host-key prompts itself. Reconsider only for a client with no `ssh`
  binary, such as a phone.
- **SSH port forwarding.** It leaves a background process and a free local port to manage. The
  stdio bridge needs neither.
- **Bundling cloudflared in the release archive.** Every download would grow by tens of MB for an
  optional path.

## Consequences

- Good: every transport takes one command on the server and one paste on the client. Users
  without Tailscale get three ways in. SSH exposes the least. Every front ends in the same device
  token.
- Bad: tsnet is the largest dependency yet. It also adds a second tailnet device per machine,
  which counts toward plan limits, and smithy becomes responsible for that node's keys. Quick
  tunnels are public, temporary and meant for testing. The pinned cloudflared needs a bump every
  release. SSH needs `smithy` on the host's non-interactive PATH.

## Sources

- Tailscale Serve: https://tailscale.com/kb/1312/serve
- tsnet: https://tailscale.com/kb/1244/tsnet and https://pkg.go.dev/tailscale.com/tsnet
- Cloudflare quick tunnels: https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/
