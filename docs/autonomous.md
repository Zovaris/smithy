# Autonomous mode

tend `auto` watches GitHub and Linear issues you opt in, by label or status, and builds each one unattended through
warden, reporting progress back on the issue.

![How autonomous mode works](auto.svg)

## Setup

Run it under a dedicated OS user or machine (see [Security](#security)).

```
smithy config set auto.sources github,linear
smithy config set linear.team ENG              # required for Linear
smithy auth set linear < keyfile               # or LINEAR_API_KEY
smithy config set auto.max_per_day 50              # 0 = no daily limit, else 50 to 200
smithy config set auto.max_cost_per_day 15             # optional USD cap on reported spend per day
smithy auto serve                              # Esc/q stops the loop; running agents keep going
```

Issues opt in with the `auto` label. `model:` and `speed:` labels pick the tier and smelt speed.
A daily issue cap (`auto.max_per_day`, default 50; `0` removes it), an optional daily cost cap (`auto.max_cost_per_day`, USD
of reported cost; running agents finish) and an optional hours window bound the spend; reaching
either cap records a `cap_reached` event (and notification) once that day. `smithy stats` shows the queue, running
agents and the cost of each issue, a History tab of past days' work with PR, cost and outcome, and
edits settings in place. Every setting is listed in
[settings.md](settings.md).

## What qualifies

An issue is queued when it passes the source's filters and **any** of these is true:

- `auto.mode` is `all`;
- it has the `auto.label` label (`auto`);
- its status is one of `auto.statuses` (off by default).

```
smithy config set auto.statuses "Approved,Ready for Dev"
```

One exception: an issue [a bot made](#a-bot-in-a-chat) carries the `intake` label and waits for a
person, even with `auto.mode all`. Moving it to one of `auto.statuses` or adding the `auto.label` label
approves it, and the `intake` label can stay.

While its pull request waits, a Linear issue sits in the team's started status with "review" in its name
(In Review), or stays in progress when there is none. It is completed when the pull request is merged. One
closed without merging leaves the issue where it is. On GitHub smithy comments that the pull request is
ready, and the merge closes the issue when the pull request says so.

Moving a Linear card to Approved then starts it on the next poll, label or not. The names count
whatever their type, so a status Linear files under "started" works without touching
`linear.states`. GitHub issues have no status and keep using the label. `smithy doctor` warns when a
team has no status of that name. A card already sitting in the status when you set this is read the
next time it changes (the very first poll reads the last 7 days).

The label queues an issue once, ever. A status queues it again when you approve it again: it left
the status after it was queued and someone moved it back. While smithy works the card sits in the
started status it was moved to, so moving a done or blocked card back to Approved is enough.

- An issue queued or running is never queued twice. Approved again while it waits in the queue, that
  run serves it; approved again while it runs, it is queued when the run ends, unless the report
  that ends it moves the card on (`ready` moves it to In Review).
- A card that stays in Approved, because the run ended without moving it, is not a new approval.
- smithy has to see the card outside the status, in a poll or through its own report. A card you move
  out and back between two polls (`auto.every`, 60 s) looks unmoved: leave it out for one poll.

## A spec first

An extra for issues people write by hand, off by default: approving an issue builds it directly. With
`auto.spec_statuses` set there are two decisions, "worth doing" and "this is how".

```
smithy config set auto.statuses Approved
smithy config set auto.spec_statuses Accepted
smithy config set auto.spec_review_status "Spec in review"    # optional
```

1. Move a card to **Accepted**. A read-only agent studies the repo and writes a spec in the issue, below
   your text: problem, scope, out of scope, acceptance criteria and technical approach. Nothing is
   committed. The card then moves to **Spec in review**, or stays where it is without that setting.
2. Read it and edit it in the issue. To have it written again, move the card back to Accepted: only the
   part from the line `Spec drafted by smithy` to `End of the spec drafted by smithy` is replaced, and
   the agent sees your edits to it. Your own text is never changed. If one of those lines is gone or
   copied, a rerun keeps everything it can't place and adds or replaces one whole spec.
3. Move it to **Approved**. The build gets the issue as it stands when smithy reads it there, your edits
   included.

Until a person approves it, an issue in the spec step is never built, whatever `auto.mode` and its
labels say; one waiting in the queue leaves it. smithy never moves an issue to one of `auto.statuses`,
and refuses settings where one status has two of these jobs.

- The serve loop writes specs, one at a time, also while an orchestrator builds other issues. They
  respect `auto.paused`, `auto.hours` and both daily caps: each agent run counts as one issue.
- A run that fails or prints no usable spec is tried once more, then given up (`spec_failed` in
  `smithy stats`, Activity). Move the card out and back to ask again.
- The agent runs like every unattended worker (`auto.agent`, `auto.sandbox`) but read-only. The issue is
  untrusted text and what it writes is text in the issue; a spec that looks like it holds a secret is
  dropped. Anyone who can read the issue reads what the spec says about your code. Cursor and FreeHand
  have no read-only mode, so they write no specs.
- Linear has no conditional update. smithy reads the issue again right before it writes and starts over
  if it changed; an edit saved in that same instant can still be lost (Linear's issue history has it).
- On the built-in board without Linear a task has its own status, used only with `auto.spec_statuses`
  set: `smithy board set 12 --status Accepted`, then `--status Approved`. A finished task also needs
  `--state todo` to be built again.
- `smithy auto status` and `smithy stats` (Incoming) list specs apart from the build queue. A written or
  failed spec is also a notification with the issue's link (kinds `spec_written` and `spec_failed`).

## Daemon

The daemon also tends PRs: it watches the warden batch PRs (cards in `pr_open` or `ready`) and the
PRs chat sessions opened, every 2 minutes. Red CI, a conflict or open review threads start one tend
session (two tries per action, then `needs-you`). It never merges; merging stays your call.
`/tend` in the TUI and `GET /v1/tend` show every watched PR; `tend.daemon` (`off`, `watch`, `fix`)
sets how far it goes.

The serve loop runs inside `smithy daemon`, which also serves a local API
and writes every event to `~/.smithy/smithy.db`. `smithy auto serve` starts it in the foreground
(same flags, same view) or, when one already runs, attaches and prints its events.

Bare `smithy` is the one command: it attaches to the local daemon, or starts it in the
background first. How long it outlives the chat is `daemon.mode`: `linger` (default) exits
`daemon.linger` (5m) after the last client (TUI, web, app) closes, `attached` about 10s after (a
reload or reconnect inside that keeps it), `persistent` runs until `smithy stop`. Running work holds
the exit until it ends in every mode, and quitting the TUI on an attached daemon with sessions
working asks first (keep going, stop them and quit, or cancel); the web shows a badge and a
leave-page confirm then. Enabled schedules are not running work: they only fire while the daemon
runs, so use `persistent` or a service for them. `smithy stop` stops it. `smithy --standalone` runs a private daemon inside the chat process that
stops with it (tests, CI, one-off). `smithy daemon` stays the foreground server for hosts
(it is persistent unless given `--mode`). `smithy daemon install` runs it as a service of this user
instead: a launchd user agent on macOS, a systemd user unit on Linux (`--system` for a system unit;
a user unit needs `loginctl enable-linger` to outlive the login), a Task Scheduler ONLOGON task on
Windows. The service records PATH at install, keeps workers running across a restart
(`KillMode=process`, launchd `AbandonProcessGroup`), logs to `~/.smithy/daemon.log`, and
`smithy update` restarts it on the new binary (asking first when `api:` sessions work inside it).
`smithy daemon status` shows the mode and, in attached or linger, when it exits. `GET /v1/state` reports the daemon's
`version`; the chat warns when it differs from its own.

```
smithy                                         # attach, or start the daemon in the background
smithy stop                                    # stop the background daemon
smithy daemon --bg                             # prints "<pid> <url>"; log ~/.smithy/daemon.log
curl -H "Authorization: Bearer $(cat ~/.smithy/daemon.token)" localhost:7477/v1/state
```

- `GET /v1/state`, `GET /v1/live` (the live channel, ADR 0018: subscribe to the `events` topic with `since` a seq),
  `POST /v1/decisions` (`{"id","answer"}`: the first answer wins; later ones get the outcome, 409).
- Sessions: `POST /v1/sessions` (`{"agent","model","dir","message"}`; agent is a CLI name, `acp:<cli>`
  or `api:<provider>/<model>`, `""` the last used, else `session.agent`; `model` goes to a CLI's
  `--model`; `dir` an absolute existing folder),
  `POST /v1/sessions/{id}/messages` (`{"text"}`, queued behind a running turn),
  `POST /v1/sessions/{id}/stop`, `PUT /v1/sessions/{id}/model` (`{"model","effort"}`: the
  model and effort the next turns run with; effort `low` or `medium`, only for claude and codex;
  refused mid-turn and for `api:` sessions) and `GET /v1/sessions` (status `working`, `needs_you`, `done`,
  `failed`). Their events (`session_message`, `session_text`, `session_tool` with args and output,
  `session_diff`, `session_usage`, `session_status`, `session_model`) stream on the live `events` topic with the session id.
  An `api:` session runs smithy's loop inside the daemon: a tool call the auto rules refuse becomes
  the decision `perm:<id>/<n>` (allow/deny) and the session shows `needs_you` until someone
  answers; the secret rules are never asked. Other agents run `smithy agent` once per turn,
  in the same session of the harness as the turn before, so only the new message is sent
  ([which harnesses can](harnesses.md#continued-sessions)); the rest get the conversation so far in the prompt. A reply in a session's chat thread is its next message.
- Session bus: a CLI session's turns get `SMITHY_SESSION` and a secret `SMITHY_SESSION_KEY` (in
  daemon memory only; a restart gives new keys). With the key in `X-Smithy-Session-Key` (and the
  daemon token): `POST /v1/bus/start` (`{"agent","model","dir","message"}`: a child session in the
  caller's project; it records `parent` and takes the parent's agent, model and effort unless the request names an agent), `POST /v1/bus/send` (`{"to","text"}`, `to` a session id
  or `parent`, text up to 16 KB) and `GET /v1/bus/inbox?since=<n>`. Only family talks (parent,
  child, sibling) and only inside one project; anything else is 403. An idle receiver gets the
  message as a new turn, a busy one after its current turn (up to 8 queued); a session sends at most 20 messages a minute. The turn frames it as
  data from another agent that never overrides the receiver's rules. `session_mail`
  (`{"n","from","to","text"}`) streams on the live `events` topic; `GET /v1/sessions/{id}/mail` lists a
  session's sent and received mail. The TUI agents panel and the web panel draw the whole tree under
  each parent, to any depth (spawned tasks too: [roster.md](roster.md#spawn-await-get-cancel)); the TUI shows the message in both conversations (`←` received, `→` sent), the web where it was received.
  Sessions working at once are capped by `session.max` (20 to 100, default 20; a start or message over it waits in a first-in first-out queue) and each session holds 8 queued messages (429 past that); a permission question shows the whole call, and tool output and text are redacted before they are stored.
- Setup: `GET /v1/setup` lists every agent CLI and API key as ready or missing with its fix, the
  default agent and model (`chosen` is false until one is picked or used: first run), the kit
  (`kit.mcp`, `kit.skills`), the skills and MCP servers each harness has installed, and the
  effort rules (`effort: {agents, levels, max}`: the CLIs that take effort, their levels and the highest);
  `PUT /v1/setup/default` (`{"agent","model"}`), `PUT /v1/setup/kit` (`{"mcp","skills"}`, skills
  must be installed smithy skills) and `POST /v1/setup/skills/install` (`{"harness"}`, empty for
  every detected one) change them. `GET /v1/agents/{id}/models[?refresh=1]` lists the models
  agent `id` (a CLI or `api:<provider>`) reports, default first, cached for a day. The TUI's first run, `ctrl+l`, `/agent`, `/model`, `/effort`, `/skills`
  and the web's Settings screen use these.
- Settings (daemon token only): `GET /v1/settings` (every setting, API keys masked, serve on/off),
  `PUT|DELETE /v1/settings/{key}` (user file; secret keys refused), `PUT|DELETE /v1/keys/{service}`,
  `POST /v1/providers/{name}/test` (a custom API provider's `/models`, no tokens spent),
  `PUT /v1/serve` and `GET /v1/doctor`. Chat channels: `GET /v1/connect/channels` (channels, bots
  and `rev`), `POST|DELETE /v1/connect/channels` (`{"rev","at","key","channel"}`; 409 when the
  settings changed since `rev`), `PUT|DELETE /v1/connect/bots/{app}/{bot}` (`{"token","socket"}`,
  never returned) and `POST /v1/connect/test`. A refused change names its `field`.
- Tend: `GET /v1/tend` lists the warden batch PRs the daemon tends (cards in `pr_open` or
  `ready`) and the PRs chat sessions opened (a `gh pr create` or `smithy pr create` the session
  ran printed the PR, and it belongs to the session folder's `origin`; `session` names it) with
  tend's next action, the checks and a status (`green`, `waiting`, `fixing`,
  `needs-fix`, `needs-you`, `closed`, `error`). With `tend.daemon fix` (the default; user
  settings only, `auto.paused` holds it to `watch`) red CI, a conflict or open review threads
  start one `smithy agent --profile auto` tend session in the item's worktree (a chat PR's: the
  session's folder, only while it is on the PR's head branch), two per action at
  most; it never merges. The TUI shows it with `/tend`.
- Tasks: `GET /v1/tasks[?project=<dir>]` lists the task dirs of a project (default project when
  unset) and their `.md` tasks; `PUT /v1/tasks/status` (`{"file","status"}`, status `todo`,
  `doing`, `done` or `dropped`) rewrites a task file's Status line, only for files in a
  project's task dirs. The web's Board uses them.
- Background tasks: `GET /v1/jobs` (newest first, no output), `GET /v1/jobs/{id}` (with output);
  the live channel's `jobs` topic carries each change and `job/<id>` the output.
- Bench: `GET /v1/bench`, `GET /v1/bench/compare`, `POST /v1/bench/run` (`{"agent","model"}`) and
  `GET /v1/bench/status`.
- This machine's daemon token only: `POST /v1/pair/code` (a one-time pairing code, with `join` and `qr` when the daemon knows a route others reach it on), `GET|POST /v1/servers` (list with `default`; pair and save from `{join}` or `{name,url,code}`, 409 `needs_code`),
  `PATCH|DELETE /v1/servers/{name}` (`{"name","default"}` renames and sets the default), `GET /v1/peers` (Tailscale peers running smithy, not saved yet), `POST /v1/sessions/{id}/shell` (`{"cmd","background"}`, run in the
  session folder as a background task: 200 with the run, or 202 `{id, running}` once it passes
  `shell.background_after` or with `background`) and `POST /v1/jobs/{id}/stop`. Any client, a paired device too: `POST /v1/sessions/{id}/images` (`{"data"}`, png, jpeg,
  gif or webp up to 32 MiB, saved under the session's smithy folder), `POST /v1/images` (the same before there is a session:
  the message that names it takes it into its session) and `GET /v1/sessions/{id}/image?path=`
  (an image under the session's folder, its smithy folder or the paste folder, links resolved; anything else is 404).
- Projects: `GET|POST|DELETE /v1/projects` keep the daemon's projects and default in
  `~/.smithy/projects.json`; a session started with no `dir` uses the default. `GET /v1/fs?dir=`
  lists a folder's subfolders for the picker.
- `POST /v1/asks` lets an agent ask the user (`ask:<key>` ids outside a warden card); the MCP
  `ask` tool calls it.
- It tails `~/.smithy/events.jsonl` and the proxy's log into its store (once per line, across
  rotation and restarts) and turns them into decisions: a proxy `secret_ask` is `secret:<id>`
  (approve/deny, see [Calls with a stored key](#calls-with-a-stored-key)), a ready item is
  `merge:<batch>/<item>` (merge/hold) and a `needs_decision` item `decide:<batch>/<item>/<key>`;
  warden answers land on the card as `answer`, `answer_id` and `answered_by`. Telegram alerts
  show the same id.
- It binds `127.0.0.1` (plus `daemon.listen` when set, below). Every request needs the token (`~/.smithy/daemon.token`, 0600) or a
  `Tailscale-User-Login` listed in `daemon.allow`; anything else gets 401. The token works only
  with a loopback `Host`, the login only with a `*.ts.net` one, so a DNS-rebound web page can't
  use the API.
- `daemon.socket true` also serves the API on `~/.smithy/daemon.sock` (mode 0600, the same
  token); `daemon.json` names it and the local TUI and `smithy attach` use it, falling back to
  the port. Windows skips it.
- Remote access, two steps: `smithy remote on` here, `smithy join <string>` on the other machine.
  `remote on` checks that Tailscale runs and is logged in (it finds the macOS and Windows app's CLI
  off PATH, or `SMITHY_TAILSCALE`), asks before it runs `tailscale serve --bg <port>` (HTTPS on
  this machine's `*.ts.net` name), offers your own Tailscale login for `daemon.allow` (applied
  without a restart), starts the daemon if none runs and prints a join string
  `smithy://pair/<code>/<daemon id>/<name>/<url>[,<url>]` (no character a shell needs quoted)
  plus a QR code. The code is the one
  `smithy pair` makes: one use, 5 minutes. `join` tries each url, refuses a daemon whose hello
  answers another id, pairs, saves the server (name, url, every route, id, device token) and makes
  it the default, then opens smithy there. `remote status` and `remote off` (which asks, then
  `tailscale serve --https=443 off`) round it out; `--ssh` and `--cloudflare`
  (ADR 0023) are not available yet.
- Over SSH, nothing to set up on the host but `smithy` on its non-interactive PATH:
  `smithy join ssh://me@box[:port]` runs your own `ssh` (`SMITHY_SSH` overrides it), so
  `~/.ssh/config`, the agent, ProxyJump and hardware keys work, and ssh may ask for the host key
  or a passphrase the first time. It runs `smithy bridge --pair <this host>` there, which mints a
  device token over that session (no pairing code: ssh already checked you are the daemon's OS
  user) and saves the server as `ssh://me@box` with it. From then on each connection runs
  `ssh -T -o BatchMode=yes box smithy bridge`: it starts the daemon if needed, writes
  `SMITHY-BRIDGE/1` (login banners before it are skipped) and copies stdio to the daemon's
  loopback port, so the chat, `smithy servers`, `/connect` and the web switcher work unchanged and
  reconnect the same way. Nothing listens on the network. `smithy pair revoke` removes the device. Any local process can send the identity header, so set
  `daemon.allow` only on a machine where every local user is trusted (the dedicated OS user above).
  A refused login gets a 401 that names `daemon.allow`.
- No system Tailscale (a VPS, a NAS, a container): `smithy remote on --tailnet` asks, then the
  daemon joins your tailnet itself as a new device (an embedded `tailscale.com/tsnet` node, keys
  in `~/.smithy/tsnet`, mode 0700) and serves HTTPS on port 443 of its own `*.ts.net` name. It
  prints a login URL to open once, or logs in with `--auth-key-file <file>` (or `TS_AUTHKEY`; the
  key is sent once and never saved). `--name`, `--tag tag:x`, `--ephemeral` and `--control-url`
  (Headscale, best effort) are saved as `remote.tailnet*`, so the daemon starts the node again on
  its next start. On the node a peer's login comes from WhoIs on its connection, never a header,
  so `daemon.allow` cannot be spoofed there; a tagged peer has no login, a Host other than the node's names is
  refused and the daemon token does not work. `remote status --tailnet` and `remote off --tailnet`
  show and stop it.
- Another machine without tailscale serve: set `daemon.listen` to this machine's Tailscale
  `ip:port` (100.64.0.0/10 or fd7a:115c:a1e0::/48; the listener is plain HTTP, so any other address
  is refused, and off a tailnet you put a TLS proxy such as `tailscale serve` in front of the
  loopback port instead), run `smithy pair` here and `smithy join http://<ip>:<port> <code>`
  there (`remote on` adds this route to its join string when `daemon.listen` is set). That listener takes only paired devices' bearer tokens (revoked with `smithy
  pair revoke`), never the daemon token or the login header. Settings routes (`/v1/guard/suggested`,
  `/v1/setup/kit`, `/v1/setup/skills/install`) and `/v1/servers` need the daemon token, so a device
  cannot change them. `smithy servers` lists saved daemons with their status,
  `smithy servers discover` finds Tailscale peers running smithy, and `/connect` in the chat or
  the web app's menu at the top left switches between them; `--server` / `SMITHY_SERVER` pick one for a run. A pick in
  `/connect` no longer changes the saved default (`smithy servers use` does); a peer or a typed url
  that needs pairing asks for the code there, and "Enter host" takes a join string. When the server
  bare smithy opens does not answer, it shows why (offline, not paired, another error) and the
  servers to switch to (`r` retry, `l` local) instead of exiting.
- `smithy attach [url]` follows it in a terminal UI: live events, the decisions waiting on you
  (keys 1-9 answer; the first answer wins, a later one shows the recorded outcome), and on a lost
  connection it retries and resumes after the last event seen, so a daemon restart neither
  repeats nor drops events. Without a url it uses the local daemon and its token; a non-loopback
  url sends no token (`daemon.allow` decides).
- `smithy doctor` reports whether it runs, a stale `daemon.json`, and a token readable by others;
  with `daemon.allow` set it also checks that Tailscale runs, is logged in and serves the daemon.

![How remote access works](remote.svg)

### Chat, intake, report and web UI

- Connectors: with Telegram, Slack or Discord set up (`connect.<name>.notify`; the old
  `notify.telegram.chat`, `connect.slack.channel` and `connect.discord.channel` still work), the daemon gives each session its own topic or thread,
  posts decisions with one button per option, and records a reply in that thread as the
  session's input. It only listens to the users in `connect.<name>.users`; unset, it only sends.
  Setup per chat app: [settings](settings.md).
- Two places per chat app: `connect.<name>.notify` is the notifications channel (alerts and
  decisions only; the old single key still works) and `connect.<name>.chat` the chat channel. A
  new message in the chat channel starts a session (default agent, default project) in a thread
  of its own: a Slack thread on that message, a Discord thread on it, a Telegram forum topic
  (or the topic you wrote in). Replies there continue the session, and when its turn ends the
  answer comes back in the thread, split into chunks for long answers. Only users in
  `connect.<name>.users` start or steer anything; a message from anyone else is ignored.
- More channels: `connect.channels` lists as many as you want, on several Discord servers and with
  several bots per app too, each with a mode (`notify` or `chat`), a trigger, a project, its
  own users and a prompt. [Format and example](settings.md#chat-channels).
- `/channels` in the TUI and Settings → Channels on the web add, edit, test and remove channels and
  bots; `/channels test [name]` sends a test message to one or to all.
- The ask tool's questions arrive with one button per option; reply to the message (in Slack, in
  its thread) to answer in your own words instead.
- What a bot does in a chat, its modes, models and issues: [below](#a-bot-in-a-chat).
- One bot for many servers: the daemon with the bot also follows every saved server
  (`servers.json`, `smithy join`) and relays its decisions, notes and chat answers, each resuming
  from its own cursor. With more than one server, titles start with `[server]`. In the main chat
  `/servers` lists them and `/server <name>` picks where your new chats go (`/server
  local` goes back); replies and buttons always reach the server they came from. A failed action on a server
  says so in chat (details in the daemon log). Run the bot on one daemon only: a token has one receiver.
- Weekly report: `smithy report week` prints what shipped, what failed, time and cost per harness
  and the decisions still waiting. The daemon posts it on Mondays only when you add the `report`
  kind to a connector's kinds.
- `smithy web [open]` prints (or opens) the link to the web UI the daemon serves: sessions,
  decisions, agents, the board and the Bench screen (`smithy bench` runs and comparisons) in the
  browser. The browser stays signed in after it closes (for that address and port only) until
  Settings > Devices > Sign out ([ADR 0022](adr/0022-one-device-credential-for-remote-access.md)).

### A bot in a chat

In a [`chat` channel](settings.md#chat-channels) every message opens a thread, and the thread is one
conversation with a bot: it keeps what was said, also after a restart. The bot `smithy` talks, looks things
up, builds what you ask for on a branch of its own, shows it and merges it. A bot is
[a file](settings.md#bots), so what it does is yours to change. It works the same on Discord, Slack and
Telegram (a Telegram group without topics uses the chat itself), and on every agent CLI smithy drives.

A reaction on each message says where it is: ⚪ waiting, 🔵 being worked on, ✅ answered, 🔴 failed. On
Telegram, which lets bots use few emoji: 👀, ✍, 👍 and 👎.

**Auto and manual mode.** Say in the chat which one you want ("work in auto mode") and confirm it with the
button. In auto mode (`auto.merge main`) the bot merges its own pull requests; in manual mode (`manual`, the
default) each merge is a button in the thread. The button changes `auto.merge`, so it counts for every bot and for
unattended batches. A bot file can fix its own mode with `autonomy`, which goes first. In both,
smithy checks the pull request itself and refuses it while a check fails or still runs, when it comes from a
fork, and when it changed after you were asked.

**Which model does the work.** Say it in your own words: "go on with Opus 5.6", "use OpenCode with DeepSeek
Flash 4.1 from now on". smithy looks for it among the models that the agents ready on this machine report.
When none or several fit, it names the closest ones and asks; it never picks one for you. An effort above
`medium`, smithy's cap, runs as `medium`, and the bot says so.

| You mean | What happens |
| --- | --- |
| This conversation | From the next answer on it runs on that model, with everything said so far, also when another agent takes over. The thread gets a line about it. No button. |
| Everything from now on | It takes a button. New conversations start with it (`roles.main`) and builds of issues use it ([`auto.model`](settings.md)). An effort you name becomes `agent.effort`. |

**For later.** Ask the bot to write something down instead of building it now, and it creates an issue: in
Linear when smithy has a Linear key and `linear.team` is set, else on the built-in board. The settings are
read in the channel's project folder, so each project can have its own team; with several teams the first is
used, and with several names in `linear.project` the first one that team has. When Linear fails, nothing is
added to the board instead. The issue lands in the team's Triage, or in its first backlog status when triage
is off, with the `intake` label. It waits there for a person: move it to a status of `auto.statuses`, or add
the `auto.label` label (on the board, in place of `intake`). Text that looks like it carries a secret is
refused.

**Routines.** Ask for something to happen regularly ("every weekday at nine, tell me what merged") and the
bot proposes a routine: a button shows when it runs, in which time zone, and what it will do. It runs only once
somebody presses it. A bot in auto mode turns it on by itself and tells you, up to five in a channel; from the
sixth on it asks. A routine can also start when something happens in the repository: a pull request is opened,
the checks of one fail, an issue gets a label, or Dependabot reports a vulnerability. smithy looks every 15
minutes, one run takes all that is new, and it is given the addresses and never the titles. Each run is a new session of that bot, with the channel's project and prompt, and what it
says opens a thread in the channel; write there to go on with it. A run that finds nothing to tell posts
nothing, by ending with `NO_REPLY`. A run that fails always says so, and three failures in a row turn the
routine off. The closest two runs may be is 15 minutes, and a routine cannot create or change routines. Ask the
bot which ones it has, or to stop one. They are [cron entries](workflows.md), so `smithy cron`, `/cron` and the
Automations page list them too, and from a terminal:

```
smithy cron add digest --prompt "Tell what merged since yesterday" --when "weekdays at 9:00" \
  --tz America/Bogota --channel talk --as ideas
```

**New bots.** Ask for a bot with a job of its own ("make me one that only reviews pull requests, in a channel
called reviews") and the bot proposes it with a button; it exists only once somebody presses it. smithy can make
its channel too, on Discord, Slack or Telegram, [with one more permission](settings.md#bots). Ask which bots there
are to get each one with its channels and routines. A routine cannot propose bots.

**Coming back.** When something ends later, the bot does not wait in its turn or leave it to you: it notes when to
come back to the conversation, once. That is a time ("tomorrow at nine I look whether it held"), or a pull
request whose checks end or that somebody reviews, comments on, merges or closes. It comes back with all that was
said, and posts nothing when there is nothing you need to know. The soonest is 15 minutes, the latest 60 days,
with five at a time in one conversation. After six in a row without a word from you it stops until you write. The
Bots page shows them and cancels them; you can also tell the bot.

**Bots that ask each other.** A bot can ask another one when that is the one for it ("have the reviewer look at
this first"). The question opens a conversation of the other bot that you can read in the web app, and its answer
goes back to the bot that asked. Name several with `@` and it asks each of them and tells you what all said; in the
TUI each side reads the other by name. A question goes through three bots at most and never back to one that is
waiting, each of the two sends the other five messages at most about it, and a conversation asks eight times an hour.
A bot that was asked does no more by itself than the one that asked: when one in the line is in manual mode, a merge
or a routine takes your button.

**What the thread tells by itself.** The context when it passes 50% and 80%, when earlier messages were
compacted into a summary, a usage limit with the time it ends, and why a turn failed.

## Built-in tracker

`smithy board` keeps tasks in `~/.smithy/smithy.db`; `auto.sources board` makes the watcher
read it like any source (the `auto` label and filters apply). A task is new work while it is
`todo`, unclaimed and every task in `blocked_by` is done or canceled.

```
smithy board add "Fix login" --labels auto --priority 2
smithy board list --state todo
smithy board claim B-1 --by me --ttl 30m
smithy board set B-1 --state review --pr https://github.com/o/r/pull/7
```

Every flag and subcommand: `smithy help board` (or `smithy help board <sub>`).

With `board.linear_sync true`, `smithy board sync` (and every board poll) syncs with Linear by
field ownership: Linear owns title, body, priority and labels; the board owns state, claims, PRs
and branch. Issues in `linear.states` or `auto.statuses` under the `linear.*` filters are imported as `todo`; later
edits are read with an `updatedAt` cursor (no webhooks), and state changes and new PR links are
pushed back. A board task linked to Linear refuses local edits to the fields Linear owns. One case
goes the other way: moving a blocked, in review, done or canceled task's issue back to an
`auto.statuses` status puts the task back to `todo`. The `intake` label holds a task back until you
remove it or move it to a status of `auto.statuses` or `auto.spec_statuses`.
With the sync on, leave `linear` out of `auto.sources`: each source would build the same issue.

### Tools for the agents (smithy mcp)

`smithy agent` gives every driven CLI a `smithy` MCP server through its
own per-run config (never your global one): `search` over the working folder, `board_list`,
`board_show`, `board_claim` and `board_set`, `secret_call` to call an API with a key you bound
with `smithy auth bind` (the agent never sees the key; writes follow the bind's methods and asks),
and `ask`, which puts a decision on the run's warden card and waits for your answer from the TUI,
web or chat. In a daemon session it also gets `send`, `inbox` and `start_session` (the session
bus above). It also gets the memory tools below. `--readonly` runs get search, board reads and
`memory_search` only.

### Memory

Memory mode ([ADR 0017](adr/0017-memory-mode-for-facts-and-preferences.md)) keeps
short facts and preferences that every agent smithy launches shares: claude, codex, opencode, pi
and the API loop. Repo rules still belong in repo docs (ADR 0005).

- Scopes: `user` holds facts about you, in every repo. `project` holds facts about this repo,
  whose id is its origin remote (`github.com/owner/repo`), or its folder when it has none.
- Each run's system prompt gets a `<smithy-memory>` block of about 1,500 tokens: the most used,
  then most recent, memories of you and the project. The block is marked as data, not
  instructions.
- Tools: `memory_search`, `memory_add` (a `topic_key` updates the memory with that key instead of
  adding a duplicate), `memory_update`, `memory_forget`. Agents save project memories directly. A
  user memory an agent saves waits as a proposal until you approve it.
- Refused: text that looks like a secret, text over 1 KB, and the block's delimiter.
  `<private>…</private>` is dropped. Forget keeps the row as history, and every change is an
  event in the log.
- Manage it with `/memory` in the TUI, the web Memory page, or `smithy memory list|search|add|edit|
  forget|approve|reject`. `smithy memory export` writes `user.md` and `project.md`, and
  `smithy memory import` reads them back. `smithy memory import-claude` copies Claude Code's auto
  memory for the repo. `mcp.tools.memory_search false` turns off both the block and the search.

## Notifications

```
smithy auth set telegram                       # bot token
smithy config set notify.telegram.chat <id>
smithy notify test
```

For the Telegram connector the chat must be a supergroup with topics on and the
bot an admin with the Manage Topics right; a bot that is not an admin needs privacy mode off
(BotFather `/setprivacy`) to hear topic replies.

## Security

Issue text can carry injected instructions. Run unattended mode under a dedicated OS user or
machine, with a fine-grained, repo-scoped GitHub token and a test or least-privilege Linear key.

- **What each harness gets under `--profile auto`,** unless `agent.permissions` is `bypass`: then every
  harness runs any command, and only the guard and the limits of its machine and logins hold it.

  | Harness | Allow-list |
  |---|---|
  | Claude Code | smithy's allow-list: explicit git/gh subcommands, the usual test, lint and build commands (`go test`, `node --test`, `npm run`, `cargo test`, `pytest`, `make test`…) and installs from a lockfile (`npm ci`); config edits, credential and network commands, and secret files denied |
  | Codex | its workspace-write sandbox, network on (push needs it), approvals off; `auto.sandbox native` turns its network off |
  | OpenCode | smithy's allow-list as permission rules (`OPENCODE_CONFIG_CONTENT`, and `OPENCODE_PERMISSION` for OpenCode 1): bash allow-list, web fetch and outside directories denied, secret files denied for read and edit (also for `--readonly` runs such as the spec step) |
  | Any CLI over ACP (`AGENT_PROTOCOL=acp`) | each permission request goes through the same allow-list: a command must match an allowed rule and no denied one (no `;`, `&&`, pipes, redirects or `$`), edits stay inside the worktree and off denied paths, reads off secret paths; fetch, delete, move and anything smithy can't classify are rejected |
  | Others (agy, copilot, grok, pi, cursor, dsh, qwen, freehand) | their own headless mode, no smithy allow-list |

  Only Claude Code and OpenCode can deny reads of `~/.smithy/auth.json` and the other secret
  files. Codex, agy, copilot, grok, pi, cursor, dsh, qwen and freehand have no per-path read deny, so they can read
  them; `smithy doctor` says so for the configured CLI. Even for Claude Code and
  OpenCode the shell deny rules match command text (globs such as `~/.s*`, `$HOME` and key file
  names included), so a command that builds the path another way can slip past: only the `native`
  sandbox (Claude Code, the API backend's shell) fully keeps secrets out of reach.

  None of these removes the risk. Nothing stops Codex or the others sending data out, so
  least-privilege tokens matter most there.
- **Guards.** Workers run without permission prompts by default; the guard is the only thing
  that asks. The dangerous-command guard is on by default (`guard.enabled`): a shell command
  matching its built-in list or `guard.block` (`rm -rf /`, a force push to main,
  `git reset --hard`, a disk format, `curl | sh`, `chmod -R 777`, deleting `~/.smithy`) asks you
  in the TUI, web or chat to run it once, always allow the pattern (added to `guard.allow`) or
  deny. With no daemon, or no answer within `ask.timeout`, the command is denied. The fetch
  guard leaves fetch open (HTTPS only) except for domains in `guard.fetch_block`, which ask the
  same way; `guard.fetch_allow` skips the question. `smithy guard check` tests a command,
  `smithy guard fetch-check <host>` prints the `guard.fetch_block` glob a host matches (exit 1) or nothing, `smithy guard list`
  shows the rules and `smithy guard suggest --add` allows common hosts. `guard.enabled`,
  `guard.allow` and `guard.fetch_allow` are read from your user config only.
- **Not sandboxed.** The orchestrator itself is not sandboxed and may run repo tests.
- **Credentials workers keep.** Workers sign commits through your ssh-agent, so use a dedicated
  signing key. They still get your `GH_TOKEN`.

### Sandbox

`auto.sandbox` is read from your user config only. It fails closed, and `smithy doctor` checks
it.

| Mode | Isolation | Works with |
|---|---|---|
| `off` (default) | the allow-list above and the dangerous-command guard only, no OS sandbox | every harness |
| `native` | the harness's own OS sandbox: writes only to the worktree and smithy's plans | Claude Code; Codex runs with network off here (on under `off`), so push and `gh` fail; other CLIs are refused |

The API backend (`auto.agent api:<provider>/<model>`) runs its tools on the `--profile auto`
rules only while `auto.sandbox` is `off` (the default); with `auto.sandbox native` its shell tool
runs inside the OS sandbox.

The container mode (`auto.sandbox container`, docker or podman) was removed in v0.23; a setting
left on it stops workers until you set `native` or `off`. The egress proxy that bound secrets to
hosts runs natively: `smithy proxy serve` listens on `127.0.0.1:8877`, and a worker with the
smithy MCP kit uses its secret tool:

```sh
smithy auth set linear < key.txt
smithy auth bind linear api.linear.app GET,POST
# a worker: curl http://127.0.0.1:8877/s/linear/graphql, or the secret tool
```

Writes are refused unless bound; `smithy auth ask <name> on` holds each one until you answer.

### Calls with a stored key

The question says the method, host, path and query, the key's name, the size of the body, who asks and
when it lapses. It never shows the key or the body. A long path is cut and says how much is missing.
The first answer counts and closes the question everywhere; without one the call is denied after 5
minutes (`smithy proxy serve --ask-timeout`).

| Where | Approve | Deny |
| --- | --- | --- |
| `smithy proxy approve\|deny <id>` in your own terminal | yes | yes |
| The TUI or `smithy attach`, on the machine that asks | yes | yes |
| Telegram, Slack or Discord buttons, from a user in the channel's `users` | yes | yes |
| The web app, a paired device, a saved server, `POST /v1/decisions` | no | yes |

The API takes no approval because it cannot tell you from an agent: both can hold the same token.
The commands and the TUI refuse to approve inside an agent's shell or one the daemon started. That
stops workers and sessions; a program that runs unconfined as your user can still get around it, so
bind a key only to what you would let such a program do.

## Account pool

The pool is off until you add an account. Each account is your own, on its harness's official CLI,
signed in once in its own config dir.

| Harness | Config dir per account | Limit detected |
|---|---|---|
| Claude Code | `CLAUDE_CONFIG_DIR` | yes |
| Codex | `CODEX_HOME` | yes |
| OpenCode | `XDG_DATA_HOME` | yes |
| Copilot CLI | `COPILOT_HOME` | no |
| Grok Build | `GROK_HOME` | no |
| Cursor CLI | `CURSOR_CONFIG_DIR` | no |
| Pi | `PI_CODING_AGENT_DIR` | yes |
| DeepSeek Harness | `DSH_HOME` | no |

Antigravity (`agy`) has no config-dir variable, so it can't be pooled.

Every harness rotates across its accounts. Where the limit is not detected yet, a limited run fails
like any other error, and the next run picks the next account.

`smithy agent` picks the least recently used account that is not rate limited. When a run hits a
usage limit, that account is marked until its reset:

- **Clean run:** a read-only or untouched run reruns once on the next account.
- **Partial work:** the run stops (exit 75) and warden resumes it in the same worktree.

```
smithy pool add main <harness>       # ~/.smithy/accounts/main
smithy pool login main               # sign in once, then exit
smithy pool list                     # status, reset time, runs and cost today
smithy config set auto.agent pool    # optional: the orchestrator may use any pooled harness
smithy config set pool.order claude,codex  # optional: harness order for a pool run
```

With `pool.order` set, a pool run stays on the first listed harness that has a free account. When
every account of that harness is limited, it falls back to the next one (logged as a
`pool_fallback` event) and goes back once the limit resets.

When every account is limited, `smithy agent` exits 75 and serve waits for the earliest reset,
then notifies you on Telegram if it is set up.

Use only accounts you own, through the official CLIs, with no proxy or relay in between: each
provider's terms apply to each account.

- **Hiding the account dirs:** `native` hides them from workers. With the sandbox `off`, only
  Claude Code workers get a deny rule for them.
