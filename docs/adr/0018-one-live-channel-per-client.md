# 0018 · One live channel per client: stdlib WebSocket with topics and resume

- Status: accepted; Auth bullet amended by [0022](0022-one-device-credential-for-remote-access.md) (ticket instead of `?token=`, which TK-242 removed on 2026-12-13)
- Date: 2026-12-01

## Context and Problem Statement

Each client opens one SSE stream (`/v1/events`) and also polls REST from about 27 timers
(`setInterval`, `time.NewTicker`, `tea.Tick`). Roughly 14 of those timers ask for git and gh
state, panels or tend on a fixed interval. Idle tabs keep making requests. HTTP/1.1 allows 6
connections per origin, which a few panels can use up. Today nothing pushes changes on one
connection, and nothing types its messages for both Go and TypeScript. The full research is in
TK-125, with weights measured with esbuild and gzip: Connect 35 KB, centrifuge 24 KB, nats.ws
56 KB, and a hand-written WebSocket client about 1 KB.

## Decision Outcome

One WebSocket per client at `GET /v1/live`, built on the standard library only. There are no new
Go or npm dependencies and no protobuf.

- **Handshake and frames.** The daemon upgrades the request itself: `http.Hijacker` plus
  `Sec-WebSocket-Accept` as in RFC 6455 §4.2.2. The frame code (text, ping/pong, close, masking,
  continuation) moves out of `apps/cli/internal/surface/connect/ws.go` into one shared internal package, so the
  client and the server use the same reader and writer. A message may be at most 1 MiB, and
  anything larger closes the connection with code 1009. The server pings every 30 s and drops a
  client after 2 missed pongs.
- **Auth.** The same token as REST: `Authorization: Bearer`, or a one-use ticket from
  `POST /v1/live/ticket` (`?ticket=`) for browsers, which cannot set headers on a WebSocket
  (ADR 0022). A token in the query is refused. Behind `tailscale serve`, the proxy's login header works as
  it does for REST. `Origin` must be the same origin, as for the other mutating routes.
- **Envelope.** Every frame is one JSON object, shaped like JSON-RPC 2.0 without the `jsonrpc`
  field:
  `{id?, method?, params?, result?, error?: {code, message}, topic?, seq?, epoch?, ts?, data?}`.
  - A call goes from client to server as `{id, method, params}`, and the reply is
    `{id, result}` or `{id, error}`.
  - The live methods are `subscribe {topics, since?: {topic: seq}, epoch?}`, `unsubscribe {topics}`
    and `ping`.
  - The server pushes events as `{topic, seq, epoch, ts, data}`. `seq` grows by one per topic.
    `epoch` changes when the daemon restarts. `ts` is the server time in Unix ms, used to measure
    latency.
- **Topics.** `events` carries today's whole SSE stream. `session/<id>` carries one session's
  events. Later PRs add `git/<dir>`, `gh/<repo>`, `panels`, `tend` and `linear/*`. A topic is a
  string, and a subscriber may list as many as it wants.
- **Resume.** Each topic keeps a ring buffer of the last 1000 events. On reconnect the client
  sends `since` and the `epoch` it last saw. If the epoch matches and `since` is still in the
  buffer, the server replays the missing events. Otherwise it sends
  `{topic, method: "snapshot", data}` with the current state, and the client replaces its copy.
  This is centrifuge's offset-plus-epoch recovery.
  *Update (v0.33):* a subscriber may send `compact: true` (the web app does). The stored backlog
  then comes in its short form: the parts of a streamed answer joined, and what a later event
  replaces left out. Each batch but the last carries the `since` it was asked with, so a client cut
  off half way asks for the whole of it again. A backlog takes one place in the send queue.
- **Compression.** *(v0.33)* A browser on another machine gets `permessage-deflate` (RFC 7692, no
  context kept between messages) for messages of 1 KB or more, and REST answers in gzip. On
  loopback nothing is compressed.
- **Back-pressure.** Each connection has a bounded send queue of 256 frames. If the queue fills,
  that connection is closed with code 1013. The client reconnects and resumes, so a slow reader
  never blocks the hub.
- **Commands stay REST.** Only subscriptions and live events use the socket. Moving calls onto it
  would be a later, separate decision.
- **SSE stays one release.** `/v1/events` was the fallback. The web client switched to it
  after 3 failed WebSocket attempts, and `?transport=sse` forced it.
  *Update (v0.28, TK-135):* removed. Every client uses `/v1/live`; a saved server's socket goes
  through the `/v1/servers/<name>` proxy.
- **Types.** Go structs are the source. `tools/gen-ts` uses only the standard library (`go/ast`,
  `go/types`). It writes `apps/web/src/lib/api.gen.ts` from the envelope, the method table and the
  REST payload types. CI runs it and fails when `git diff` is not empty. Because this is a build
  tool, it would be allowed a dependency, but it does not need one.
- **TUI.** The TUI uses the same WebSocket through the Go client in the shared frame package. A
  Unix domain socket for it may come later: it only changes the dialer, not the protocol.
  *Update (v0.28, TK-135):* `daemon.socket` (off by default) adds `daemon.sock` in the smithy
  home, mode 0600, with the same token rules; the local TUI dials it first and falls back to
  TCP. Windows skips it.
- **Fallback polling.** When TK-12 webhooks are configured, GitHub and Linear changes arrive as
  pushes. Without them, one slow daemon-side poll publishes to the `gh/*` and `linear/*` topics.
  Clients never poll.

### Considered and rejected

Connect: 35 KB, a buf toolchain, and one stream per subscription. gRPC-Web: needs a proxy.
Twirp: no streaming. TypeSpec: a third source of truth. centrifuge: 24 KB and untyped. NATS:
56 KB. WebTransport: no QUIC in the standard library. One multiplexed SSE stream with typed REST
came second, and it is kept as the fallback.

## Consequences

- Good: an idle client makes no requests except pings. A client uses one connection, whatever the
  number of panels. Events are pushed, and replayed after a reconnect. There are no new
  dependencies, the web client is about 1 KB, and Go and TS share one set of types.
- Bad: we own the framing, fragmentation, ping and back-pressure code, so it needs `-race` and
  fuzz tests. Each topic's ring buffer holds up to 1000 events in memory. Until v0.28 there
  were two transports to keep working.
