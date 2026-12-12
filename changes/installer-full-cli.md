### Highlights

- One install: `install.sh` installs the full CLI with its skills. The server, client and both roles
  are gone, so a fresh install chats without a saved server.

### Details

- `install.sh` no longer asks server, client or both. `--server`, `--client` and `--both` are
  accepted and ignored. The daemon starts when bare `smithy` needs it; `smithy daemon install`
  stays a separate, optional service command.
- The installer no longer sets `client.local_daemon off`, which left a client install unable to chat
  without a saved server.
