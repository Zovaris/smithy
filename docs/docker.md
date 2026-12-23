# Always-on smithy in Docker, with Discord and Linear

One container runs `smithy daemon` all the time: it talks to you in Discord, polls Linear for issues
you labeled, builds them in one repo and opens the pull requests. It needs no public port: Discord is
an outbound connection and Linear is polled. The image is described in
[deploy/docker/README.md](../deploy/docker/README.md); read [Security](autonomous.md#security) before
you turn unattended builds on.

**Run one daemon per bot token and one per tracker.** A bot token has one listener, and the queue of
issues is local to each daemon, so two daemons that poll the same Linear team (or the same GitHub
repo) can both take the same issue. To move to another machine, stop the old daemon first.

You need Docker with Compose 2.24 or later, and `gh` signed in on the machine that builds the image.

## 1. Build and start

```sh
git clone https://github.com/Zovaris/smithy && cd smithy/deploy/docker
cp .env.example .env && chmod 600 .env
GH_TOKEN=$(gh auth token) docker compose build     # used by the build only
```

Edit `.env` (git ignores it): `GH_TOKEN`, a fine-grained token limited to your repo, and the four
`GIT_*` lines, the name and email of the commits. Then:

```sh
docker compose up -d
docker compose exec smithy smithy doctor
```

The first start installs the skills into Claude Code and Codex.

## 2. Sign in the agent CLI

Any one of these:

```sh
docker compose exec smithy claude auth login          # Claude Code; follow the link it prints
docker compose exec smithy codex login --device-auth  # Codex
```

or `ANTHROPIC_API_KEY` in `.env` for Claude Code. Then name the CLI that builds issues:
`docker compose exec smithy smithy config set auto.agent claude` (or `codex`).

## 3. Clone the repo

git uses `GH_TOKEN` through `gh`, over HTTPS (the image has no ssh client):

```sh
docker compose exec smithy git clone https://github.com/<owner>/<repo>.git /work/<repo>
```

Then set `SMITHY_REPO=/work/<repo>` in `.env`, run `docker compose up -d` again, and make the clone the
default project, the one a Discord message starts a session in:

```sh
docker compose exec smithy sh -c 'curl -fsS -H "Authorization: Bearer $(cat ~/.smithy/daemon.token)" \
  -H "Content-Type: application/json" -d "{\"dir\":\"$PWD\",\"default\":true}" http://127.0.0.1:7477/v1/projects'
```

The daemon works in that folder; the worktrees it makes go beside it, in `/work/worktrees`. Set
`SMITHY_REPO` only after the clone: Docker creates a missing folder as root, and the clone then fails.

`/work` is a named volume. To keep the clones in a folder of the host, set `SMITHY_WORK` to the folder
that holds them (not to the clone itself). On Linux it must belong to uid 10001
(`sudo chown -R 10001:10001 <folder>`).

## 4. Discord

1. In the [Discord developer portal](https://discord.com/developers/applications) create an
   application with a bot and turn on its **Message Content** intent.
2. Invite the bot to your server with View Channel, Read Message History, Send Messages, Create Public
   Threads and Send Messages in Threads.
3. Turn on Developer Mode in Discord, then copy the ids of two text channels (one for notifications,
   one for chat) and your own user id.

```sh
docker compose exec smithy smithy auth set discord      # paste the bot token; it is not shown
docker compose exec smithy smithy config set connect.discord.notify '"<channel id>"'
docker compose exec smithy smithy config set connect.discord.chat '"<channel id>"'
docker compose exec smithy smithy config set connect.discord.users '"<your user id>"'
docker compose restart
```

Keep both pairs of quotes around an id: without the inner ones it is saved as a number and its last
digits are rounded.

A message in the chat channel starts a session in a thread, and replies there continue it. Alerts and
decisions go to the notifications channel. Only the users listed are heard; with none, the bot only
sends. To test, run `docker compose exec smithy smithy` and type `/channels test`.

## 5. Linear

```sh
docker compose exec smithy smithy auth set linear       # paste a personal API key
docker compose exec smithy smithy config set auto.sources linear
docker compose exec smithy smithy config set linear.team ENG
docker compose exec smithy smithy config set auto.max_cost_per_day 15
docker compose exec smithy smithy auto on
```

The daemon now takes issues of that team that have the `auto` label and are in a backlog or unstarted
state, moves each to a started state and attaches the pull request. Merging stays yours. Narrow it with
`linear.project`, `linear.states` and the other [settings](settings.md); `smithy auto status` shows
the queue and `smithy auto off` stops new work.

## Secrets

| Secret | Where | Variable, if you prefer `.env` |
|---|---|---|
| Discord bot token | `smithy auth set discord` | `DISCORD_API_KEY` |
| Linear key | `smithy auth set linear` | `LINEAR_API_KEY` |
| GitHub token | `.env`, or `docker compose exec smithy gh auth login` | `GH_TOKEN` (or `GITHUB_TOKEN`) |
| Claude Code | `claude auth login` | `ANTHROPIC_API_KEY` |
| Provider key for `api:` sessions | `smithy auth set <provider>` | none: only the stored key is read |

A variable wins over the stored key. Prefer the store for the Discord token: the agents the daemon
starts inherit its environment, all of it except the Linear key. `docker inspect` shows variables too.

## Upgrade, back up, remove

Re-creating the container keeps everything in the volumes: `data` (`~/.smithy`: settings, stored keys,
threads, queue, sessions), `claude`, `codex`, `gh` and `work`. Work running at that moment stops.

```sh
git pull
GH_TOKEN=$(gh auth token) docker compose build --pull
docker compose up -d                                  # installs the new release's skills
```

`docker compose down` keeps the volumes; `docker compose down -v` deletes them, logins and clones
included. The `data` volume holds both the stored keys and the key that opens them, so protect a
backup of it like a password.
