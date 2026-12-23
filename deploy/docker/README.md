# smithy in Docker

A Linux image with the smithy release binary and the agent CLIs (`claude`, `codex`) installed.
The container runs `smithy daemon` in the foreground as a non-root user (`smithy`, uid 10001).

For an always-on daemon use [`compose.yaml`](compose.yaml): it keeps settings, logins and clones in
volumes and publishes no port. [docs/docker.md](../../docs/docker.md) is the guide, with Discord and
Linear. The rest of this page is the image by itself.

## Build

smithy's `install.sh` checks the release's build attestation with `gh`, and `gh attestation verify`
needs a GitHub token. Pass a token as a build secret. It is read during the build and is not stored
in any layer:

```sh
GH_TOKEN=$(gh auth token) docker build -t smithy-local -f deploy/docker/Dockerfile \
  --secret id=gh_token,env=GH_TOKEN .
```

To build the binary, web app and skills from this checkout instead, without a token:

```sh
docker build -t smithy-local -f deploy/docker/Dockerfile --build-arg SMITHY_SOURCE=checkout .
```

It skips the checksum and attestation checks (there is no release to check), reports version `dev`, and
the entry point copies the skills it was built with.

Build arguments:

- `SMITHY_SOURCE` (default `release`): `release`, or `checkout` for the code in the build context.
- `SMITHY_VERSION` (default `0.32.0`): the GitHub release to install (v0.28 or later).
- `AGENT_CLIS` (default `"claude codex"`): agent CLIs by catalog name. Each must be an
  `npm install -g <package>` entry in `apps/cli/internal/agent/agents/catalog/catalog.go`
  (for example `opencode`). The others (`agy`, `grok`, `cursor`) install by curl and are refused.

The image is built for the Docker host's architecture (amd64 or arm64).

## Run the daemon

The default is loopback only: the port is published on `127.0.0.1` of the Docker host, so only
this machine can reach the API.

```sh
docker run -d --name smithy \
  -p 127.0.0.1:7477:7477 \
  -v smithy-data:/home/smithy/.smithy \
  -e ANTHROPIC_API_KEY \
  smithy-local
```

The API needs the daemon token even on loopback (see Connect a client). If the Docker host already
runs a smithy daemon on 7477, publish another host port, such as `-p 127.0.0.1:17477:7477`.

Publishing without the address (`-p 7477:7477`) opens the port on every interface of the Docker
host. Only use that deliberately. The API still refuses a request whose Host is not `localhost` or
`127.0.0.1`, so a machine on your network gets 401 even with the token.

The `smithy-data` volume keeps `~/.smithy` (config, `smithy.db`, `daemon.token`, `auth.json`)
across restarts and re-creation. `-e ANTHROPIC_API_KEY` passes the key from your shell at run time;
the image itself holds no keys.

Mount a work folder to let agents work on your code: `-v <folder>:/work`, where `<folder>` holds your
clones (worktrees go beside a clone). On Linux it must belong to uid 10001, which owns the files
agents write. Agent CLI logins are in `~/.claude` and `~/.codex`: add
`-v smithy-claude:/home/smithy/.claude -v smithy-codex:/home/smithy/.codex` to keep them.

The entry point installs the skills on a container's first `smithy daemon` start (it downloads them
from the release; without network the daemon starts anyway and the next start tries again). For a CLI
you add with `AGENT_CLIS`, run it once, then `docker exec smithy smithy skills install`.

## Supply a key

An agent CLI reads its own variable: pass `-e ANTHROPIC_API_KEY` for Claude Code, or sign in with
`docker exec -it smithy claude auth login` or `codex login --device-auth`. `api:<provider>/<model>`
sessions read only the key stored in the volume:

```sh
docker exec -i smithy smithy auth set anthropic < ./anthropic.key
docker exec smithy smithy auth list
```

`auth set` reads the key from stdin only. For GitHub pass `-e GH_TOKEN`: `gh`, smithy and git (over
HTTPS) all use it. Which variable each service reads: [docs/docker.md](../../docs/docker.md#secrets).

## Connect a client

The image sets `SMITHY_DAEMON_LISTEN_ALL=1`. The daemon then listens on every interface of the
container at port 7477, so the published port reaches it. Publish it on `127.0.0.1` (the example
above) to keep it on this machine. Outside the image the default holds: the daemon listens on
`127.0.0.1` only, and refuses the opt-in unless the daemon token check is on.

The port takes the same token as the loopback API:

- `GET /v1/hello` needs no token. It answers with the version and the daemon's id.
- Every other `/v1` route needs `Authorization: Bearer <daemon.token>`, or it gets 401. Pairing
  (`/v1/pair`), webhooks (`/v1/hooks/...`) and paired devices are not served on the port: pair from
  inside the container (`docker exec`).
- The request's Host must be `localhost` or `127.0.0.1`. That is the check loopback has always had,
  so a client that reaches the host by its LAN address gets 401 even with the token.

The token is the daemon's own key: anyone who has it controls the daemon's sessions and stored keys.
It is `/home/smithy/.smithy/daemon.token` in the volume: 32 random bytes, written by the daemon on
its first start (mode 0600). Keep it out of images and scripts that get shared.

```sh
TOKEN=$(docker exec smithy cat /home/smithy/.smithy/daemon.token)
curl -s http://localhost:7477/v1/hello
curl -s -H "Authorization: Bearer $TOKEN" http://localhost:7477/v1/servers
```

Use the CLI inside the container, which needs no port:

```sh
docker exec -it smithy smithy            # the TUI
docker exec smithy smithy daemon status  # pid, address, mode
```

Pairing another machine, and `daemon.listen` with a Tailscale IP, stay separate choices: the port
above is for a client on the Docker host, not for a remote device.

## Verified

With v0.32.0 on linux/arm64 (Docker 28.0), using `compose.yaml` unless noted:

- The build succeeds and the attestation check ran. It installs smithy 0.32.0 with its model helper
  `smithy-ai`, Claude Code 2.1.357, Codex 0.180.0 and gh 2.108.0.
- The daemon starts, `GET /v1/hello` answers and the health check passes. The skills are in
  `~/.claude/skills` and `~/.agents/skills` after the first start, and a restart does not install them again.
- After the container is re-created, the settings, stored keys, daemon token, `~/.claude`, `~/.codex`
  and the clone are still there. The daemon also starts again after `docker kill`.
- `docker compose stop` ends the daemon cleanly with exit code 0. A first start without network
  starts the daemon without the skills.
- git clones a public repo over HTTPS, commits with the `GIT_*` identity and gets `GH_TOKEN` from gh.
- With `docker run` and the port on `127.0.0.1`: `/v1/hello` gives 200 without a token; `/v1/servers`
  gives 200 with the token, and 401 without it or under another Host; `POST /v1/pair/code` gives 401.
- No key or token is in the image's environment, history or files.

[`tests/docker/e2e.sh`](../../tests/docker/e2e.sh) builds the image from the checkout and takes one idea
from Discord to its pull request, re-creating the container twice on the way. Discord, Linear, GitHub and
the agent CLI are stand-ins. It needs Docker and Go, no account, and takes about a minute after the
build. It is not part of `tests/run.sh`.

## Not included

- **A sandbox for workers.** `auto.sandbox native` needs bubblewrap and socat, which are not installed.
- **An ssh client.** git reaches GitHub over HTTPS.
- **Tailscale, cloudflared, the desktop app and the Go source.** The image runs a built binary.
- **Agent CLIs other than the defaults.** Add them with `AGENT_CLIS` (npm-installable only).
