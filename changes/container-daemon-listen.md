### Highlights

- The Docker image's published port reaches the daemon: `docker run -p 127.0.0.1:7477:7477` (the
  README's command) works. Outside the image nothing changes; the daemon still listens on loopback only.

### New

- `SMITHY_DAEMON_LISTEN_ALL=1` makes the daemon listen on every interface (port `daemon.port`). It
  refuses to start without the daemon token. Every `/v1` route but `GET /v1/hello` needs the daemon
  token with a loopback Host; pairing, webhooks and paired devices are not served on that listener.

### Details

- TK-227. `ListenAll` (auth.go) binds `0.0.0.0` and refuses an empty token; `ContainerHandler`
  (server.go) gates `/v1` on `Authorize`. The Started hook (main.go) serves it in place of the
  loopback TCP server and reports `daemon.json`'s address as `127.0.0.1:<port>` so local clients keep
  working. The Unix socket is unchanged.
- The image sets the opt-in (`deploy/docker/Dockerfile`) and exposes 7477. It holds no token; the
  daemon creates `daemon.token` in the volume on first start, as before.
