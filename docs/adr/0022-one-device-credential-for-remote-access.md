# 0022 · One device credential for remote access

- Status: accepted; amends the Auth bullet of [0018](0018-one-live-channel-per-client.md)
- Date: 2026-12-04

## Context and Problem Statement

v0.30 ("Remote") lets other machines reach a daemon through several fronts (see
[0023](0023-remote-transports.md)). Today each front authenticates in its own way: the daemon
token on loopback, the `Tailscale-User-Login` header on a `*.ts.net` Host, and paired device
tokens on `daemon.listen` only. The login header comes from `tailscale serve`, but any local
process can send it with a `.ts.net` Host. So `daemon.allow` trusts every local user, and
`smithy doctor` warns about it. `tailscale serve` does not accept a device token at all. The live
channel takes the token in `?token=`, which a reverse proxy logs. RFC 6750 §2.3 says a query
string token "SHOULD NOT be used" unless no header can carry it. The pairing lockout is keyed on
`RemoteAddr`, and every client behind a proxy has the address `127.0.0.1`. The research is in
TK-163 (auth, tailscale).

## Decision Outcome

The per-device bearer token (`smd_...`) is the one credential for every client that is not one of
the daemon owner's own processes. That covers the TUI, the CLI, the web UI, the PWA and the
desktop app. A device gets its token by redeeming a one-time pairing code.

- **Accepted on every front.** A device token is valid on any listener and any allowed Host.
  That includes loopback, `daemon.listen`, a `*.ts.net` Host behind `tailscale serve`, and Hosts
  the user adds for a proxy (`daemon.hosts`). The daemon token stays the local owner's
  credential and works on loopback only.
- **Tailscale login header verified.** The daemon accepts `Tailscale-User-Login` only after a
  whois of the connecting peer confirms it: `tailscale whois` for system Tailscale, and
  `LocalClient().WhoIs` for the embedded node. It ignores an unverified header. This removes the
  "any local user" warning from `smithy doctor`.
- **Two scopes.** `rw` (the default) gives full access, including browsing the disk and creating
  projects. `ro` allows reads only. There are no roles beyond these two.
- **Device records.** Each device has an id, name, scope, created time, last seen time and last
  address. `smithy pair list|revoke` and Settings > Devices list and revoke devices. Revoking a
  device also closes its open live sockets. The daemon keeps last seen in memory and writes it
  to disk at most once a minute.
- **Live channel by ticket.** A browser gets a ticket with `POST /v1/live/ticket` (bearer auth)
  and opens `/v1/live?ticket=...`. A ticket is random and single use. It is valid for 30 s and
  bound to the identity that asked for it, so a URL that lands in a proxy log stops working
  almost at once. Clients that can set headers keep `Authorization: Bearer`: the TUI, the CLI
  and the desktop app's native socket. `?token=` worked in v0.30 with a deprecation line; its removal is the TK-242 amendment below. The Origin check on the upgrade stays.
- **Pairing limits.** The per-address limit (5 wrong codes in 15 min) stays. A new global cap
  cancels every open code after 10 wrong codes in 15 min across all addresses; the owner then
  runs `smithy pair` again. A locked-out request gets `429` with `Retry-After`. Behind a proxy,
  the daemon reads the client address from `X-Forwarded-For` or `CF-Connecting-IP` only when the
  request comes from an address in `daemon.trusted_proxies` (empty by default). Otherwise all
  proxied clients share one bucket, and the global cap bounds it.
- **Local-only stays local-only.** These still require the local owner: minting pairing codes,
  other devices' records, saved servers, settings, setup and metrics.
- **Amendment (2026-12-13, TK-242): `?token=` is removed.** The live channel takes a ticket from
  `POST /v1/live/ticket` (`/v1/live?ticket=...`), or `Authorization: Bearer` from clients that can
  set headers. The daemon answers `/v1/live?token=` with 401, and the web client has no query-token
  fallback: a daemon without tickets (before v0.30) is not supported and must be updated. The
  deprecation log line and the v0.31 date in the bullet above are gone with it.
- **Amendment (2026-12-04): settings follow the device scope.** A client must be able to configure
  its server: an rw device (or a verified Tailscale login) reads and changes settings (`GET`, `PUT`, `DELETE /v1/settings`), from
  no foreign origin. An ro device reads them and gets 403 on writes. Secrets are never returned to
  anyone (masked as in the local UI) and never written through settings; keys (`/v1/keys`) and
  provider tests stay local-only. So do the settings that decide who reaches the daemon or what
  its agents may do (`daemon.allow`, `daemon.origins`, `daemon.listen`, `daemon.trusted_proxies`,
  `daemon.port`, `daemon.socket`, `remote.*`, `connect.*.users`, `provider.*`, `decide.url`,
  `*.key_env`, `guard.*`, `kit.*`, `auto.sandbox*`, `stack.*`, `files.show_sensitive`): a device
  gets 403 on them, so it cannot widen its own access.

- **Amendment (2026-12-24): the browser remembers its token.** The web UI used to keep the token of
  its link in `sessionStorage`, so a new tab was "Not signed in". It now moves to `localStorage`
  once the daemon has taken it. Settings > Devices > Sign out drops it in every tab and ends this
  browser's notifications. A token the daemon refuses is forgotten, and the page says "Not signed in"
  without asking again. The daemon did not change: it still reads only the `Authorization` header.
  - A cookie (`HttpOnly`, `SameSite=Strict`) was the other choice. It is worse on loopback: cookies
    ignore the port, so the browser would send the daemon's credential to every other program that
    serves a page on `127.0.0.1`, two daemons on one machine would overwrite each other's, and a page
    on another local port is same-site, so each read and write would need its own forgery check.
    `localStorage` belongs to one scheme, host and port, and is never sent by itself, so a foreign or
    DNS-rebound page has nothing to use.
  - What it costs: the token stays in the browser's profile, readable by the same user who can read
    `daemon.token`, and a script running in the page could read it, as it could before (the page's
    Content-Security-Policy allows only its own scripts). While the daemon is stopped, another program
    on its port gets the same origin and could read it: on a machine shared with people you do not
    trust, sign out. Signing out does not change the daemon's token; to end one device for good,
    revoke it.

### Considered and rejected

- **Keep the login header without verification.** Local users can forge it.
- **Bearer token in `Sec-WebSocket-Protocol` (the Kubernetes approach).** The token is still a
  header a proxy can log, and `wsframe` would have to select and echo a subprotocol.
- **Token in the first socket message (OWASP's suggestion).** Every topic subscription would have
  to wait for an auth step, which the ticket avoids.
- **Finer roles (RBAC).** Two scopes cover "my laptop" and "a screen that watches". More roles
  would be a feature for its own sake.

## Consequences

- Good: one credential, one way to revoke and one audit trail, whatever the front. Tokens no
  longer appear in URLs. The global cap bounds a distributed pairing brute force, and one client
  behind a proxy can no longer lock out everyone else.
- Bad: browser clients make one extra request each time they connect the socket. (The live channel
  had two auth paths for one release, v0.30; the query-token path was removed in TK-242.) Whois adds a call per request on the header path (cached
  per peer). Every mutating route must enforce `ro`, so each new route needs a test for it.

## Sources

- RFC 6750 §2.3, bearer tokens in the query string: https://datatracker.ietf.org/doc/html/rfc6750
- OWASP WebSocket Security Cheat Sheet (validate Origin, no tokens in URLs): https://cheatsheetseries.owasp.org/cheatsheets/WebSocket_Security_Cheat_Sheet.html
- Tailscale Serve identity headers: https://tailscale.com/kb/1312/serve
