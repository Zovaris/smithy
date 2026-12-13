# smithy in Docker

A Linux image with the smithy release binary and the agent CLIs (`claude`, `codex`) installed.
The container runs `smithy daemon` in the foreground as a non-root user (`smithy`, uid 10001).

## Build

smithy's `install.sh` checks the release's build attestation with `gh`, and `gh attestation verify`
needs a GitHub token. Pass a token as a build secret. It is read during the build and is not stored
in any layer:

```sh
GH_TOKEN=$(gh auth token) docker build -t smithy-local -f deploy/docker/Dockerfile \
  --secret id=gh_token,env=GH_TOKEN .
```

Build arguments:

- `SMITHY_VERSION` (default `0.31.0`): the GitHub release to install (v0.28 or later).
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

Mount a work folder to let agents work on your code:
`-v "$PWD":/work`. Files they write are owned by uid 10001.

## Supply a key

Either pass it as an environment variable at run time (`-e ANTHROPIC_API_KEY`, `-e OPENAI_API_KEY`,
`-e GEMINI_API_KEY`, `-e OPENROUTER_API_KEY`, `-e DEEPSEEK_API_KEY`), or store it in the volume:

```sh
docker exec -i smithy smithy auth set anthropic < ./anthropic.key
docker exec smithy smithy auth list
```

`auth set` reads the key from stdin only. An environment variable wins over the stored key.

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

- `docker build` succeeds. The attestation check ran (no "not checked" message).
- `smithy version` prints `0.31.0`; `claude --version` prints `2.1.346 (Claude Code)`;
  `codex --version` prints `codex-cli 0.177.3`.
- The daemon starts as the container command. `GET /v1/hello` on `127.0.0.1:7477` inside the
  container returns `{"smithy":true,"version":"0.31.0"}`.
- The image has no provider keys or tokens in its environment or files.
- The port (the `SMITHY_DAEMON_LISTEN_ALL` change). The release image above predates it, so the
  next release is the first that publishes the port. Tested with a test-only image built from a
  linux/arm64 binary of this branch, run as `docker run -d -p 17477:7477 -v <volume>:/home/smithy/.smithy <image>`:
  `GET /v1/hello` without a token gives 200; `GET /v1/servers` gives 401 without a token, with a
  wrong one, and with the token under a non-loopback Host; with the token on `localhost` or
  `127.0.0.1` it gives 200; `POST /v1/pair`, `POST /v1/pair/code` and `POST /v1/hooks/github` give
  401 without a token. With `SMITHY_DAEMON_LISTEN_ALL=0`, the same published port gets an empty
  reply, as before. The image's environment has no key or token.

## Not included

- **The model helper `smithy-ai`.** v0.31.0 predates it (it was added to the release build on
  Dec 10, after v0.31.0 was published), so no published release ships it. Without it, sessions that
  call a provider API directly (`api:<provider>/<model>`) cannot reach a model. Sessions that run
  through an agent CLI are not affected. Rebuild with `--build-arg SMITHY_VERSION=<release>` once a
  release that ships it exists.
- **Agent CLI logins.** `claude /login` and `codex login` store credentials in `~/.claude` and
  `~/.codex`, which are not in the volume. They are lost with the container. Use the API key
  environment variables, or add volumes for those directories.
- **Skills.** `smithy skills install` found no harness at build time. Run
  `docker exec smithy smithy skills install` once the container is up.
- **Tailscale, cloudflared, the desktop app, the web UI build, and the Go source.** The image
  runs the release binary.
- **Agent CLIs other than the defaults.** Add them with `AGENT_CLIS` (npm-installable only).
- **gh** stays in the image (it was installed for the attestation check). Nothing in it is a
  credential.
