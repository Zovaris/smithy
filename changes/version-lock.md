### Highlights

- The web app, the desktop app and the TUI now run exactly the same smithy version as the daemon
  they talk to. On a mismatch they stop with "This app is vX, the daemon is vY. Update to
  continue." and one button that updates the side that is behind.

### Details

- On connect a client reads `GET /v1/hello` and compares major.minor.patch; a dev build on either
  side is not checked. Clients send `X-Smithy-Version`, and the daemon answers any other version
  with 426 Upgrade Required and both versions; `GET /v1/hello` stays open (TK-243).
- The one-click update: the page the daemon serves reloads (the daemon serves its own build). The
  desktop app installs its update through its updater and restarts when the daemon is newer. When
  the daemon on this machine is older, `POST /v1/update` runs `smithy update` and restarts the
  daemon on the new binary (service or background), and the page reloads once hello answers with
  its version. A daemon on another machine shows `smithy update` to run there.
- The TUI exits with the same message and the command: `smithy update` when the daemon is newer,
  `smithy stop, then smithy` when the daemon on this machine is older, `smithy update` on the server
  when a remote one is.
- Daemons before this release have no `POST /v1/update`: update them once by hand with
  `smithy update`. ADR 0024 amended: no supported version range.
