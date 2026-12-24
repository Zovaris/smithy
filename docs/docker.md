# Always-on smithy in Docker, with Discord and Linear

One container runs `smithy daemon` all the time: it takes ideas in Discord, plans them, keeps them as
issues in Linear, and builds the ones you approve in one repo, up to the pull request. It needs no
public port: Discord is an outbound connection and Linear is polled. The image is described in
[deploy/docker/README.md](../deploy/docker/README.md), with the safe ways to
[reach it from another machine](../deploy/docker/README.md#from-another-machine); read
[Security](autonomous.md#security) before you turn unattended builds on.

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

The first start installs smithy's skills and the Design Atlas ones into Claude Code and Codex.

**From a branch or your own changes.** The build above installs a published release. To run the code of
the checkout instead, build with `SMITHY_SOURCE=checkout`, which needs no token (about 2 minutes;
nobody has attested that build but you):

```sh
SMITHY_SOURCE=checkout docker compose build
docker compose up -d
```

**Your project's tools.** The image has Node, npm and Bun. When a plan needs another tool, such as Go or
Python, the plan says "Installs on this machine: go", and Approve installs it with
[mise](https://mise.jdx.dev) into the `tools` volume. A compiler or a Debian package goes in the image: set
`APT_TOOLS` or `NPM_TOOLS` in `.env` before the build ([build arguments](../deploy/docker/README.md)).

## 2. Sign in the agent CLI

Any one of these:

```sh
docker compose exec smithy claude auth login          # Claude Code; follow the link it prints
docker compose exec smithy codex login --device-auth  # Codex
```

or `ANTHROPIC_API_KEY` in `.env` for Claude Code. Then name the CLI that plans ideas, writes specs and
builds issues: `docker compose exec smithy smithy config set auto.agent claude` (or `codex`).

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

Sections 4 and 5 need v0.33 or later (`docker compose exec smithy smithy version`; a build from a
checkout says `dev`). Two text channels: in one you talk with smithy and have
things built, the other gets the news.

1. **The bot.** In the [Discord developer portal](https://discord.com/developers/applications) click
   New Application. On its **Bot** page turn on **Message Content Intent** (the other two privileged
   intents stay off) and save, then Reset Token and copy the token.
2. **The invite.** Copy the Application ID from the **General Information** page into this link, open it
   and pick your server (you need Manage Server there). Its scope is `bot`; the permissions are View
   Channels, Read Message History, Send Messages, Attach Files (the whole plan of an idea is a file),
   Create Public Threads, Send Messages in Threads and Add Reactions.

   ```
   https://discord.com/oauth2/authorize?client_id=<application id>&scope=bot&permissions=309237746752
   ```

   In a private channel, add the bot under Edit Channel → Permissions as well.
3. **The ids.** In Discord turn on User Settings → Advanced → Developer Mode. Then right-click a channel →
   Copy Channel ID, for both channels, and right-click your own name → Copy User ID.

Store the token, then the channels, with your ids in place of the `<…>`:

```sh
docker compose exec smithy smithy auth set discord      # paste the bot token; it is not shown
docker compose exec smithy smithy config set connect.channels '[
  {"name": "smithy", "app": "discord", "channel": "<smithy channel id>", "mode": "chat",
   "project": "/work/<repo>", "users": ["<your user id>"]},
  {"name": "alerts", "app": "discord", "channel": "<alerts channel id>", "mode": "notify",
   "users": ["<your user id>"]}
]'
```

Ids go in double quotes. The daemon picks a change up in a few seconds, without a restart. Only the
`users` of a channel are heard there. To test, run `docker compose exec -it smithy smithy` and type
`/channels test`: each channel gets a message. `/channels` alone says why one is off. Every field, and a
channel that only takes ideas: [Chat channels](settings.md#chat-channels).

## 5. Linear

Create a personal API key in Linear (Settings → Security & access) and note the team's key, the `ENG` of
`ENG-123`. Add one status to the team, `Approved` in the Unstarted category (team settings → Issue
statuses & automations): an issue there gets built. Any name works. When the team also has a started
status with "review" in its name, such as In Review, an issue waits there while its pull request does.

```sh
docker compose exec smithy smithy auth set linear       # paste the API key
docker compose exec smithy smithy config set auto.sources linear
docker compose exec smithy smithy config set linear.team ENG
docker compose exec smithy smithy config set auto.statuses Approved
docker compose exec smithy smithy config set auto.max_cost_per_day 15
docker compose exec smithy smithy config set auto.merge main     # auto mode; leave it out to press Merge yourself
docker compose exec smithy smithy doctor                # warns about a status the team does not have
docker compose exec smithy smithy auto on
```

## 6. From an idea to a pull request

A message in the smithy channel talks: the bot opens a thread and answers there, about the project or
anything else. `#smithy` builds.

1. Write `#smithy dark mode in the shop` in the channel, or `#smithy` in the thread of a conversation to
   have what you talked about planned. The bot studies the project and posts the plan in the thread: a
   summary, what it decided and the tasks. `plan.md` next to it has all of it, with the spec of every
   task. It may ask up to three questions first.
2. Reply in the thread to ask about the plan or to change it. An answer leaves the plan and its buttons as
   they are; a change brings a new plan, up to five times.
3. Press **Approve**. The issues are created in Linear with their specs, in **Approved**, and smithy builds
   them in order. With **Manual** they are created in Triage or the first backlog status and each is built
   when you move it to **Approved**. **Cancel** creates nothing.
4. When a task is blocked, the thread says why. Talk about it there to sort it out, then press **Try
   again**, or **Stop** to leave it.
5. When a pull request is ready, smithy runs what it built and shows you: screenshots, requests with their
   answers, a command's output, whatever fits. In auto mode it merges it once the checks pass; else press
   **Merge**. Its issues then move to Done, and the tasks that wait for it start.
6. Not what you wanted? Say it in the thread. smithy builds the change and shows it again, until you like it.

To change the mode, say it in the chat ("work in manual mode") and press the button.

A small idea is one pull request; the plan says how many a larger one gets. The tasks of one pull request
are merged into a branch `idea/…` as each turns green, so the repo's CI must run on pull requests to that
branch too (in GitHub Actions, `on: pull_request` with no `branches` filter). A repo without CI needs
`smithy config set ci.none true`.

Linear is polled every minute (`auto.every`), so a move takes up to that long to count.
`docker compose exec smithy smithy auto status` shows the queue, `smithy auto off` stops new work. An issue
you write yourself is built when you move it to Approved or give it the `auto` label. More:
[ideas](autonomous.md#ideas-from-chat), and [a spec first](autonomous.md#a-spec-first) for issues written by
hand.

**While the container is down** Discord keeps nothing for the bot: write again a message sent then, and
press again a button that said "This interaction failed". Moves in Linear are not lost. Plans and
approvals that wait survive a restart and are not posted twice. Each stop posts one "Serve stopped"
in the alerts channel once the daemon is back; to leave it out, list the other `kinds` for that channel.

## Secrets

| Secret | Where | Variable, if you prefer `.env` |
|---|---|---|
| Discord bot token | `smithy auth set discord` | `DISCORD_API_KEY` |
| Linear key | `smithy auth set linear` | `LINEAR_API_KEY` |
| GitHub token | `.env`, or `docker compose exec smithy gh auth login` | `GH_TOKEN` (or `GITHUB_TOKEN`) |
| Claude Code | `claude auth login` | `ANTHROPIC_API_KEY` |
| Provider key for `api:` sessions | `smithy auth set <provider>` | none: only the stored key is read |

A variable wins over the stored key. Prefer the store: `docker inspect` shows variables. The agents the
daemon starts inherit its environment, `GH_TOKEN` included, but not the Discord and Linear keys.

## What an agent can reach

In the image every agent runs without permission checks (`agent.permissions` is `bypass`), so the
container is the boundary. An agent can use whatever is in it: `GH_TOKEN`, the agent CLIs' logins, the
stored keys, every clone in `/work`, and the network. The issue or message it works on can carry
instructions from someone else. So:

- Make `GH_TOKEN` a fine-grained token for the repos in `/work` only (Contents and Pull requests: read
  and write), not your own login.
- Protect the default branch on GitHub with required checks. smithy does not merge a pull request with
  red checks, but an agent with the token could.
- Use a Linear key and a chat bot that reach only the team and the channels smithy needs.

To give the agents their checks back: `docker compose exec smithy smithy config set agent.permissions default`.

## Upgrade, back up, remove

Re-creating the container keeps everything in the volumes: `data` (`~/.smithy`: settings, stored keys,
threads, queue, sessions), `claude`, `codex`, `opencode`, `gh`, `tools` (what mise
installed) and `work`. Work running at that moment stops.

```sh
git pull
GH_TOKEN=$(gh auth token) docker compose build --pull
docker compose up -d                                  # installs the new release's skills
```

`docker compose down` keeps the volumes; `docker compose down -v` deletes them, logins and clones
included. The `data` volume holds both the stored keys and the key that opens them, so protect a
backup of it like a password.
