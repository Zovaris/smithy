### Details

- Security fix, container listener (`SMITHY_DAEMON_LISTEN_ALL=1`). `ContainerHandler` (server.go) exempted every OPTIONS from the daemon token, so a paired device's token got past the listener's check and reached the method-less routes (`/v1/servers/{name}/{rest...}`, `/v1/remote/tailnet`), which refused it only inside the handler. Now only a true CORS preflight from a `daemon.origins` origin (`answersPreflight`, origins.go; answered by `cors` before any route) passes without a token; every other request needs the daemon token, as on the other routes. The loopback listener is unchanged.
- `SMITHY_DAEMON_LISTEN_ALL=1` with a run that does not write `daemon.json` (`smithy --standalone`) now refuses to start with an error (main.go) instead of silently staying on loopback.
