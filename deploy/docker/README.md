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

```sh
docker run -d --name smithy \
  -v smithy-data:/home/smithy/.smithy \
  -e ANTHROPIC_API_KEY \
  smithy-local
```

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

The daemon's API listens on `127.0.0.1:7477` inside the container only. The daemon accepts a
non-loopback listen address only as a Tailscale IP (`daemon.listen`, plain HTTP, paired devices
only), and the container has none. So a plain `-p 7477:7477` does not reach it: the host gets an
empty reply. This was tested.

Use the CLI inside the container:

```sh
docker exec -it smithy smithy            # the TUI
docker exec smithy smithy daemon status  # pid, address, mode
docker exec smithy curl -s http://127.0.0.1:7477/v1/hello
```

To reach the API from a Linux host, share the host's network namespace. This is not tested here (it
does not apply to Docker Desktop on macOS or Windows):

```sh
docker run -d --name smithy --network host -v smithy-data:/home/smithy/.smithy smithy-local
curl -s http://127.0.0.1:7477/v1/hello
```

The API needs `Authorization: Bearer <daemon.token>` on every route except `/v1/hello` and pairing.
The token is `/home/smithy/.smithy/daemon.token` in the volume. Exposing the port beyond loopback
(a TCP forwarder, or `daemon.listen` with a Tailscale IP) is a deliberate decision, not a default
here.

## Verified

- `docker build` succeeds. The attestation check ran (no "not checked" message).
- `smithy version` prints `0.31.0`; `claude --version` prints `2.1.346 (Claude Code)`;
  `codex --version` prints `codex-cli 0.177.3`.
- The daemon starts as the container command. `GET /v1/hello` on `127.0.0.1:7477` inside the
  container returns `{"smithy":true,"version":"0.31.0"}`.
- The image has no provider keys or tokens in its environment or files.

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
