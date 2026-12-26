# Settings

Two JSON files, the repo's first: `<repo>/.smithy/config.json` (this repo only) and
`~/.smithy/config.json` (your defaults). In a linked worktree the repo file is the main
checkout's, so one setting holds for every worktree. You never edit them by hand:

- **use-smithy setup** asks everything up front, or each skill asks a setting the first time it
  needs it and saves your answer;
- `smithy config list` (in any skill's `scripts/`) shows each setting, its value and where it came
  from; `smithy config set [--repo] <key> <value>` changes one and `smithy config unset [--repo] <key>`
  puts it back to the default.

| Setting | Default | What it does |
|---|---|---|
| `roster` | unset (no model picked: smithy asks once, or runs the session's model and says so) | Every model with one tier (`cheap`, `mid`, `strong`, `top`), the roles it may do and its fallbacks; each role's `spawn` list; the limits `max_depth` (default 3, range 1-5) and `max_running` (default 20). Owner-only: edit it with `smithy roster`, Settings → Models or `smithy onboard`; agents cannot change it. See [roster.md](roster.md) and ADR 0025. |
| `agent.effort` | `medium` | Reasoning effort for every agent smithy starts (`smithy agent`, `smithy consult`, warden workers): `low` or `medium`. It is also the cap: `high`, `xhigh` or `max` run at `medium`. Passed as `--effort` (Claude Code) or `-c model_reasoning_effort` (Codex) and as `$AGENT_EFFORT`; CLIs without an effort flag keep their own default. Speed (`fast`/`normal`/`full`) adds agents, never effort. |
| `agent.permissions` | `default` (`bypass` in the Docker image) | `default`: each agent CLI keeps its permission checks, and unattended runs smithy's allow-list (`auto.agent`). `bypass`: every CLI, and smithy's own API loop, runs any command without asking, in chats and unattended runs. Use it only where the machine or container is the boundary: an agent can then use every login it finds there. Read-only runs, `auto.sandbox native` and the dangerous-command guard (`guard.enabled`) stay as they are. Read from your user settings only; the environment variable `SMITHY_AGENT_PERMISSIONS` changes the default. |
| `ask.timeout` | `10` | Minutes an agent waits for your answer to one of your decisions (use-smithy's stop list) before one `smithy consult` call picks. `0` = no timer: wait. Never applies to the hard floor. Auto-decisions go to `smithy decisions` (`~/.smithy/decisions/<owner>-<repo>.md`, from origin; the folder name without one); `smithy decisions pending` lists the ones you haven't kept or changed. |
| `agent.code_mode` | `false` | `true`: `smithy agent --backend api` also offers `run_code`, one sandboxed JavaScript program (QuickJS in WebAssembly: 64 MB, 30 s, no files or network) that calls the loop's tools, each still permission-checked (ADR 0013). Off until `smithy bench` shows it saves tokens. |
| `agent.timeout` | `90` | Minutes before `smithy agent` (warden workers, `--bg` runs too) kills the agent's whole process group (Unix; on Windows only the agent process), logs "timed out after Nm" and exits 124; `0` means no limit; a value that is not a number warns and uses 90. `--timeout <min>` overrides it for one run. |
| `route.domain` | unset | Comma list of the product's own nouns (`secret` for a secret scanner) that never count as risk for `smithy route`. |
| `warden.worker_model` | `route` | `route`: a tier per task; `session`: the parent's model; or one model name for every worker. |
| `tasks.commit` | ask (no default: smelt `plan` asks once) | `true`: commit specs and tasks (`docs/specs/`); `false`: keep them out of git (`.docs/specs/`). |
| `tasks.ignore` | ask (no default: asked once when `tasks.commit` is false) | `gitignore`: a committed `.gitignore` line; `exclude`: `.git/info/exclude` (this machine only). |
| `tasks.location` | `repo` | `repo`, `local` (`~/.smithy/plans`) or `board` (an external tracker: GitHub Issues, Linear, Jira; not `smithy board`). |
| `warden.merge` | unset (warden asks once per batch) | Merge mode only. Unset: warden asks once per batch in its plan line (auto or manual); `auto`: warden merges green PRs (workers never merge); `manual`: warden lists each green PR for you. A value you save counts as your words, except for the production branch (use-smithy **Merges**: only your yes). |
| `warden.cleanup` | `auto` | End finished workers and remove their worktrees and branches without asking; `ask`: warden asks before ending them. |
| `warden.stuck_minutes` | `15` | Minutes without a worker heartbeat before a working item counts as stuck. |
| `warden.max` / `warden.mode` | `5` / `smelt normal` | Parallel workers; the speed of the one check wave warden runs on the whole batch (`smelt fast`, `smelt normal`, `smelt full`) or `plain`. Workers always build at `fast`. |
| `tend.watch` / `tend.label` | `prs` / `agent` | What `/tend watch` follows (comma list of `prs`, `issues`, `actions`, `base`, `alerts`, or `all`); the issue label it may queue. |
| `tend.daemon` | `off` | How the daemon tends warden batch and chat-session PRs: `off`, `watch` (state only) or `fix` (one tend session, auto profile, for red CI, a conflict or review threads; never merges). User settings only; `auto.paused` holds `fix` to `watch`. |
| `tend.offered` | `false` | `true` once the one-time offer to set `tend.daemon` to `fix` (shown when a session first opens a PR while tend is off) was answered, yes or no; it is never asked again. |
| `stack.<key>` | unset | A command `smithy stack` can't detect (`stack.test`, `stack.single`, `stack.lint`, `stack.dev`…), set with `--repo` (without it `smithy config set` refuses, since nothing reads it there). Read from the default branch's committed config or the main checkout's local file, never a branch's own edit. |
| `decide.url` / `decide.model` | unset (off) | Optional decision model for `smithy decide`, on once both are set. `decide.url` and every `*.key_env` are read from your user settings only (a repo's are ignored with a warning), like `provider.*`, so a repo can't send a key elsewhere. A URL ending in `/scores` uses Respan's behavior format; anything else System One (Jev, Kev local, Clef, span-02). `decide.key_env` names the env var with the key (never the key), `decide.timeout` is in ms (3000). Three failed calls in a row set `decide.enabled` false; set it `true` to turn it back on. |
| `auto.sources` | `github` | Comma list of issue sources `smithy auto` polls: `github`, `linear`, `board` (the built-in tracker). |
| `auto.mode` | `labeled` | `labeled`: only issues with the `auto.label` label or in an `auto.statuses` status; `all`: every issue that passes the source's filters. |
| `auto.label` | `auto` | Label that opts an issue in (`auto.mode labeled`). |
| `auto.statuses` | unset (off) | Comma list of status names (`Approved,Ready for Dev`, any case) that also opt an issue in, whatever its labels: an issue qualifies when `auto.mode` is `all`, or it has the label, or it is in one of these statuses. An issue [a bot made](autonomous.md#a-bot-in-a-chat) always needs the label or the status, also with `all`. They count whatever `linear.states` says. Moving an issue out and back in queues it again, never while it is queued or running ([autonomous.md](autonomous.md#what-qualifies)). For sources with statuses: `linear`, and `board` with `board.linear_sync` (with `auto.spec_statuses` set, also a local task's own status, `smithy board set <id> --status`); GitHub issues use the label. `smithy doctor` warns about a name a team does not have. |
| `auto.spec_statuses` | unset (off) | Comma list of status names (`Accepted`, any case) that ask for a spec before any build: a read-only agent writes it below the issue's own text, and the issue is built only after a person moves it to one of `auto.statuses` (set that too; `smithy doctor` warns). A status here never starts a build, whatever `auto.mode` and the labels say, and can't also be in `auto.statuses`. Each spec run counts as one toward `auto.max_per_day`, and its cost toward `auto.max_cost_per_day` ([autonomous.md](autonomous.md#a-spec-first)). |
| `auto.spec_review_status` | unset | Status an issue moves to once its spec is written (`Spec in review`); unset, it stays where it is. It never starts a build and can't be in `auto.statuses` or `auto.spec_statuses`. |
| `auto.model_prefix` / `auto.speed_prefix` | `model:` / `speed:` | Label prefixes for the worker tier (`model:cheap`…) and the smelt speed (`speed:fast`…). |
| `auto.max_per_day` | `50` | Issues launched per local calendar day, `0` for no daily limit (new values are `0` or 50 to 200; a value saved before stays as saved); the rest stay queued (an `auto.hours` window across midnight can launch up to 2x this overnight). Owner-only. |
| `auto.max_cost_per_day` | | USD of reported agent cost per local day. At or over it `smithy auto serve` starts no new orchestrator until tomorrow and records `cap_reached`; workers already running finish. Only cost a CLI reports counts (Claude Code today); runs with unknown cost (codex, opencode, killed or timed-out runs) count as 0. Empty = no cap. |
| `auto.hours` | unset (always) | Launch window `HH:MM-HH:MM` in local time (`22:00-07:00` wraps midnight). |
| `auto.every` | `60` | Seconds between polls of each source. |
| `auto.retry_stronger` | `true` | `smithy auto report <ref> blocked` on a launched issue puts it back at the head of the queue once, on the next model tier (cheap → mid → strong; unlabeled → strong), instead of reporting it blocked; the retry is a `retry_stronger` event. A second failure, one already on strong, or `blocked --needs-person` (a denied command, a missing tool, key or package) is reported blocked. |
| `auto.paused` | `false` | `true` holds `smithy auto take`: nothing launches until it is `false` again. |
| `daemon.port` | `7477` | Port of `smithy daemon`'s API. This listener binds `127.0.0.1` only; `daemon.listen` adds a second one on a Tailscale address. |
| `daemon.mode` | `linger` | How long the background daemon bare `smithy`, chat and web start lives. `attached`: exits about 10s after the last client (TUI, web, app) closes. `linger`: stays `daemon.linger` after that. `persistent`: runs until `smithy stop`. Running work always holds the exit until it ends. Schedules, chat-connector replies and webhooks only run while the daemon runs (use `persistent` or `smithy daemon install`). |
| `daemon.linger` | `5m` | With `daemon.mode linger`: how long the daemon stays after the last client closes, or until running work ends, whichever is later. A duration like `30s`, `5m` or `2h`. |
| `daemon.listen` | empty | This machine's Tailscale `ip:port` (100.64.0.0/10 or fd7a:115c:a1e0::/48, e.g. `100.x.y.z:7478`) the daemon also listens on for other machines. The listener is plain HTTP, so any other address is refused: off a tailnet, leave it empty and put a TLS proxy such as `tailscale serve` in front of the loopback port. Every request there needs a paired device's token (`smithy pair`); the daemon token and the Tailscale login header are refused. Empty: loopback only. |
| `webhooks.github_forward` | empty | Comma list of `owner/repo` the daemon receives GitHub webhooks for through `gh webhook forward` (needs `gh extension install cli/gh-webhook` and the `github_webhook` secret). See [Webhooks](#webhooks). |
| `webhooks.github_events` | `pull_request,pull_request_review,check_suite,check_run,status,issues,issue_comment` | The GitHub events `webhooks.github_forward` asks for. |
| `daemon.allow` | empty | Comma list of Tailscale logins allowed through `tailscale serve` (the `Tailscale-User-Login` header). Empty: only the local token (`~/.smithy/daemon.token`). |
| `daemon.origins` | empty | Comma list of exact page origins (`https://host[:port]`, http only on localhost) a detached web client (the PWA hosted elsewhere) may call the API and live channel from. The daemon echoes exactly that origin (no `*`, no cookies); the client still needs a token or a `daemon.allow` login. Empty: off. |
| `daemon.trusted_proxies` | empty | Comma list of IPs or CIDRs of reverse proxies in front of the daemon whose `X-Forwarded-For` or `CF-Connecting-IP` names the real client, for the pairing lockout and a device's last address. Empty: every proxied client shares one lockout bucket (the global pairing cap still bounds guessing). In Docker, the published port also serves these addresses, over plain HTTP: list only a proxy that ends TLS and reaches the daemon without crossing a network. |
| `client.local_daemon` | `on` | `on`: bare `smithy` and the desktop app start this machine's daemon when none runs; `off`: they only connect, to the default saved server (else the first one). |
| `remote.tailnet` | `off` | `on`: the daemon runs its own embedded tailnet node (no system Tailscale needed; state and keys in `~/.smithy/tsnet`) and serves HTTPS on it; peers are identified by WhoIs, so `daemon.allow` logins cannot be spoofed there. `smithy remote on --tailnet` / `off --tailnet` set it. |
| `remote.tailnet_name` | empty (`smithy-<this host>`) | The embedded node's tailnet device name. |
| `remote.tailnet_tags` | empty | Comma list of ACL tags (`tag:server`) the embedded node advertises; a tagged node has no user login, so `daemon.allow` is not offered. |
| `remote.tailnet_ephemeral` | `false` | `true`: the embedded node is removed from the tailnet soon after it goes offline. |
| `remote.tailnet_control_url` | empty (Tailscale's) | The coordination server for the embedded node, e.g. a Headscale URL (best effort). |
| `daemon.socket` | `false` | `true`: the background daemon also listens on the Unix socket `daemon.sock` in the smithy home (mode 0600, same token as the port) and the local TUI uses it, falling back to the port. Skipped on Windows. |
| `files.show_sensitive` | `false` | `true`: the read-only file explorer (`/files`) shows the content and diff of sensitive files (`.env*`, `*.pem`, `*.key`, `id_*` ssh keys, credential files, and files the secret scanner flags); `false` lists them with a notice instead. |
| `ci.none` | `false` | `true`: this repo has no CI, so `smithy verify`, `smithy wait` and `smithy pr merge` take a fresh passing local test receipt (`smithy receipt run`: clean tree, tests ran) on the PR's head commit as green instead of PR checks; without one the PR stays pending. `false`: PR checks only, and no checks is never green. |
| `guard.enabled` | `true` | The dangerous-command guard: a shell command matching `guard.block` (or the built-in list) asks the user; nothing else asks. Read from your user config only. |
| `guard.block` | empty | Regexes the guard also blocks, added to its defaults (`smithy guard list`): a JSON list or one per line. |
| `guard.allow` | empty | Regexes that skip the guard; "always allow this pattern" adds to it. Read from your user config only. |
| `guard.fetch_block` | empty | Comma list of domain globs (`*.example.com`) whose fetches ask you first; fetch is otherwise open (HTTPS only). |
| `guard.fetch_allow` | empty | Comma list of domain globs fetch reaches without asking; `smithy guard suggest --add` adds GitHub, model APIs, package registries and docs sites. Read from your user config only. |
| `auto.merge` | `manual` | Merge mode for auto batches. `main` is `auto` for them, and the bot of a chat also merges its own pull requests into the default branch once their checks pass ([auto mode](autonomous.md#a-bot-in-a-chat)). With any other value the default branch stays yours (use-smithy **Merges**). |
| `auto.agent` | unset (the CLI `smithy agent` detects) | Agent CLI for `smithy auto serve`'s orchestrator and the specs: a name (`claude`, `codex`, `opencode`…) or an absolute path to one (the kind comes from the file name), or `pool` for any harness in `smithy pool`, or `api:<provider>/<model>` for smithy's own API-key loop (see [API backend](api-backend.md)). It and every worker it starts run with `smithy agent --profile auto` (passed on in `SMITHY_AGENT_PROFILE`), under these rules unless `agent.permissions` is `bypass`. Claude Code: permission mode `dontAsk`, allowed Read/Edit/Write/Glob/Grep, listed git subcommands (fetch and push only to origin, `worktree list` only), `gh pr|issue|run` read and comment commands, go/npm tests and smithy by its absolute path; denied `git -c`/`git config`, `--upload-pack`/`--receive-pack`/`--exec`/`--repo`/`--output` and URL push targets, every shell redirect (`>`) and `tee` (files are written with Edit/Write), `gh api|auth|gist|alias|extension`, `smithy auth|config|pool`, curl, wget, reading keys (`~/.ssh`, `~/.config/gh`, `~/.aws`, `~/.smithy/auth.json`, `~/.smithy/accounts`) and editing hooks, shell rc files and settings. Codex: workspace-write sandbox, network on, approvals off, so it has no guard against sending data out. `smithy doctor` runs `<cli> --version` and warns when it is missing, not headless, or codex. Run serve under a dedicated user with least-privilege tokens. |
| `auto.model` | unset (the roster, or the tier of the task) | The model every worker that auto mode launches runs on: `<agent>:<model>`, with `#low` or `#medium` for the effort, e.g. `opencode:openrouter/deepseek/deepseek-chat`. It wins over the roster, the `model:` labels and `auto.retry_stronger`. It does not change the orchestrator or the specs (`auto.agent`). Read from your user settings only. |
| `pool.order` | unset (least recently used account of any harness) | Comma list of harnesses a pool run (`AGENT_CLI=pool` or `auto.agent pool`) tries in order, e.g. `claude,codex`. It stays on the first listed harness with a free account; when every account of that harness is limited it falls back down the list (a `pool_fallback` event and a stderr line) and goes back once the limit resets. Unlisted harnesses come last. |
| `auto.sandbox` | `off` | Isolation for unattended workers (`--profile auto`) on top of the allow-list: `off` or `native`. Every `auto.sandbox*` key is read from your user settings only, never a repo's `.smithy/config.json`, and a user settings file that can't be read stops workers too. It fails closed: when the sandbox can't start (including a claude older than 2.1.331, the version these settings were verified on), the worker is not started (`smithy agent` exits 1) and serve launches nothing (logged, `orchestrator_failed` event to the TUI and Telegram). The orchestrator itself is **not** sandboxed (sandboxes don't nest) and stays on the allow-list only, so repo tests it runs go unsandboxed; every worker it starts is sandboxed. **native**, Claude Code: `--settings` turns on its sandbox (Seatbelt on macOS; bubblewrap + socat on Linux) for Bash and its children with `failIfUnavailable`, `allowUnsandboxedCommands: false`, `network.strictAllowlist` and `allowedDomains` github.com, api.github.com, api.anthropic.com, api.linear.app plus `auto.sandbox_domains`; shell writes only to the worktree, its git dir, `~/.smithy/plans`, `~/.smithy/warden` (the worker's `GOCACHE` is `~/.smithy/warden/gocache/<worktree>`) (and the system temp dir, which the sandbox always allows); `--add-dir` is narrowed to those plus the skills roots, which are write-denied; reads denied for `~/.smithy/auth.json`, `~/.smithy/auth.key`, `~/.ssh` (except git's SSH signing `.pub`; signing goes through ssh-agent), `~/.aws`, `~/.netrc`, `~/.git-credentials`, `~/.gnupg`; writes denied for hooks, git config, `.claude` and smithy config. On macOS `enableWeakerNetworkIsolation` is on by default (`auto.sandbox_weaker_net`) so `gh` can verify TLS; it opens the system TLS trust service to the worker, and turning it off breaks `gh` inside workers. SSH commit signing goes through your ssh-agent, so a worker can sign commits as you: use a dedicated signing key. On Linux, signing inside the sandbox is not supported. The worker env still carries your `GH_TOKEN`: use a fine-grained, repo-scoped token. File tools (Read/Edit/Write) run outside the sandbox and stay under the allow-list. Add hosts your tests need (e.g. `proxy.golang.org`, `registry.npmjs.org`) to `auto.sandbox_domains`. GPG signing (`~/.gnupg`) does not work inside it. **native**, codex: workspace-write with network off, so push and gh fail inside the worker (doctor warns). Other CLIs (opencode, agy, copilot, grok, pi, cursor, dsh, qwen, freehand) are refused under `native`. `container` was removed in v0.23 and is refused (set `native` or `off`). `smithy pool` account dirs are read- and write-denied to a native worker's shell. With `auto.agent pool`, native checks every harness in the pool (claude accounts need claude 2.1.331+) and an unreadable `pool.json` stops workers. `smithy doctor` checks what the mode needs. Under `native`, git reaches GitHub over HTTPS with gh's credential helper; SSH remotes don't work inside it. |
| `auto.sandbox_domains` | unset | Comma list of extra hosts a `native` worker may reach. |
| `auto.sandbox_weaker_net` | `true` | macOS native: `enableWeakerNetworkIsolation`, so `gh` and other Go CLIs can verify TLS under Seatbelt. It lets the worker reach the system TLS trust service; `false` closes that and `gh` fails inside workers. |
| `auto.session_hours` | `3` | Hours one serve orchestrator may run before `smithy agent` ends it; its workers keep going. |
| `notify.telegram.chat` | unset (off) | Telegram chat id (numeric, or `@channel`) that `smithy auto serve` notifies; the bot token goes in `smithy auth set telegram` (or `TELEGRAM_API_KEY`). `smithy notify test` sends a test message (`--all`: a sample of every kind), `smithy notify status` shows the setup. Messages are short HTML (every value escaped, link previews off): the kind, item key and title, repo, stage, model · speed, known cost, duration, the reason or pending question, and Open PR / Open issue buttons; never an issue body or a key; each (item, kind) once, at most 20 a minute (the overflow in one summary). |
| `notify.style` | `plain` | Telegram message look: `plain` (status tag, one monospace detail line) or `emoji` (an icon per line). |
| `notify.kinds` | `pr_ready,blocked,stuck,decision,orchestrator_failed,serve_down,cap_reached,limited,spec_written,spec_failed,pr_merged,ci_red` | Comma list of the notification kinds sent; drop one to turn it off. Decision alerts carry the decision id (`Decision <id>`) so an answer can name it. |
| `connect.channels` | unset | Harness build: the list of chat channels, a JSON list in your user settings (never a repo's); see [Chat channels](#chat-channels). The `connect.<app>.notify` and `.chat` keys below are the short way to set one of each and keep working next to it. |
| `connect.telegram.notify` | unset (`notify.telegram.chat`) | Harness build: numeric id of the Telegram supergroup (topics on) the daemon sends notifications to: alerts and decisions, a topic per session. Unset, `notify.telegram.chat` (the old single key) is used, else the chat channel. |
| `connect.telegram.chat` | unset (off) | Harness build: numeric id of the Telegram supergroup (topics on) used as the chat channel; it may be the same group as the notifications one. A message in its General topic starts a session in a new topic named after it; a message in a topic you made starts one bound to that topic; replies in the topic continue it and the answer comes back there. The bot must be an admin with the Manage Topics right (or privacy mode off) to hear and make topics. |
| `connect.telegram.kinds` | unset (`notify.kinds`) | Harness build: kinds `smithy daemon` sends through its Telegram connector. The daemon replaces serve's Telegram alerts there: `notify.telegram.chat` must be the numeric id of a supergroup with topics on, and the bot an admin there with the Manage Topics right (admin bots receive every message; a bot that is not an admin needs privacy mode off with BotFather's `/setprivacy`, then re-added, to hear topic replies); each session (batch/item) gets its own topic, a decision comes with one button per option (a press answers it through the daemon, and the message then shows the answer), and a reply in a session's topic is recorded as that session's `user_input`. Connectors also get kinds `pr_merged`, `ci_red` and `report` (the Monday weekly report, `smithy report week`, in the main chat). |
| `connect.telegram.users` | unset (send only) | Harness build: comma list of Telegram user ids whose button presses, topic replies and messages count. Unset, the connector only sends: nothing from the chat is heard. Everything from another chat, a bot or an unlisted user is ignored, and a button counts only on the message that asked it. |
| `connect.slack.notify` | unset (`connect.slack.channel`) | Harness build: channel id (`C…`) for Slack notifications, a thread per session. Unset, `connect.slack.channel` (the old single key) is used, else the chat channel. |
| `connect.slack.chat` | unset (off) | Harness build: channel id (`C…`) of the Slack chat channel. A top-level message there starts a session whose thread is that message's thread; replies continue it and the answer comes back in the thread. Invite the bot to the channel; it needs the same `message.channels` (or `message.groups`) event and history scope as the notifications channel. |
| `connect.slack.channel` | unset (off) | Harness build: channel id (`C…`, not a name) where `smithy daemon`'s Slack connector posts. Needs a Slack app with Socket Mode on and Interactivity on: the bot token (`xoxb-`, scope `chat:write`, and `reactions:write` to mark messages, the bot invited to the channel) in `smithy auth set slack`, the app-level token (`xapp-`, scope `connections:write`) in `smithy auth set slack_app`, and the `message.channels` bot event with scope `channels:history` (a private channel: `message.groups` with `groups:history`), or thread replies are not heard. Each session (batch/item) gets a thread rooted at a message naming it, a decision comes with one Block Kit button per option (a press answers it through the daemon, and the message then shows the answer), and a reply in a session's thread is recorded as that session's `user_input`. Nothing listens on a public port: Socket Mode is an outbound websocket. |
| `connect.push.kinds` | unset (`notify.kinds`) | Harness build: kinds `smithy daemon` sends as Web Push to every browser or installed web app that turned on Notify this device (`smithy push list`). A push carries the server, kind, title and session only, never message text. |
| `connect.slack.kinds` | unset (`notify.kinds`) | Harness build: kinds `smithy daemon` sends through its Slack connector. |
| `connect.slack.users` | unset (send only) | Harness build: comma list of Slack user ids (`U…`) whose button presses and thread replies count. Unset, the connector only sends. Anyone listed can steer a session with a reply. Everything from another channel, a bot, an edited or system message or an unlisted user is ignored, and a button counts only on the message that asked it. |
| `connect.discord.notify` | unset (`connect.discord.channel`) | Harness build: numeric id of the Discord text channel for notifications, a public thread per session. Unset, `connect.discord.channel` (the old single key) is used, else the chat channel. |
| `connect.discord.chat` | unset (off) | Harness build: numeric id of the Discord chat channel. A message there starts a session in a public thread on that message; replies in the thread continue it and the answer comes back there. The bot needs View Channel, Read Message History, Send Messages, Create Public Threads and Send Messages in Threads there, and the Message Content intent. |
| `connect.discord.channel` | unset (off) | Harness build: numeric id of the Discord server text channel `smithy daemon` posts to; the bot token goes in `smithy auth set discord` (or `DISCORD_API_KEY`). Each session gets its own public thread there, a decision comes with one button per option, and a reply in a session's thread is recorded as that session's `user_input`. The bot needs View Channel, Send Messages, Create Public Threads and Send Messages in Threads, and the Message Content intent on, or thread replies are not heard. |
| `connect.discord.users` | unset (send only) | Harness build: comma list of Discord user ids whose button presses and thread replies count. Unset, the connector only sends. Messages from a bot, a webhook, another server or an unlisted user are ignored, and a button counts only on the message that asked it. |
| `connect.discord.kinds` | unset (`notify.kinds`) | Harness build: kinds the Discord connector sends. |
| `board.linear_sync` | `false` | `true`: `smithy board sync` and the `board` source pull title, body, priority and labels from Linear (`linear.*` filters, `updatedAt` cursor) and push states and PR links back. |
| `linear.team` | unset (required) | Linear team keys smithy may work in (e.g. `ENG,OPS`); empty, the Linear source refuses to poll. Issues [a bot makes](autonomous.md#a-bot-in-a-chat) go to the first one, read as in the channel's project. |
| `linear.key_env` | `LINEAR_API_KEY` | Name of the env var holding the Linear personal API key (never the key); wins over `smithy auth set linear` (`~/.smithy/auth.json`). |
| `linear.project` / `linear.milestone` / `linear.initiative` | unset | Name filters (project: a comma list; initiative via the issue's project). |
| `linear.cycle` | unset | `current` or a cycle number. |
| `linear.states` | `unstarted,backlog` | Linear workflow state types that count as new work; statuses named in `auto.statuses` count too. |
| `session.agent` | (empty) | Agent a new session starts with when none is named: a CLI name, `acp:<cli>` or `api:<provider>/<model>`. The agent picker (`ctrl+l`, `/agent`, web Setup) sets it; empty is the last one you started a session with, else the first installed CLI. A bot whose file names no model takes this setting and never the last used. |
| `session.model` | (empty) | Model a new CLI session passes to its agent (`--model`); `/model` sets it; empty is the agent's own default. API agents carry the model in their name. |
| `session.max` | `20` | Sessions working at once, 20 to 100. A start or message over it waits in a first-in first-out queue instead of failing (`GET /v1/state` reports `sessions: {live, max, queued}`); spawned child agents queue the same way. Owner-only. |
| `context.limit` | unset | Caps the context window for every model: unset keeps each model's own window; a token count such as `400k` (the settings offer steps of 100k and a custom value; at least 1000). A cap at or above a model's window changes nothing. The cap sets the window shown as context usage, the threshold for auto-compaction (`session.auto_compact_percent` of it, or the 95% safety net with `session.auto_compact` off), how much earlier conversation a CLI turn carries, and when an API session (and the `smithy agent` API helper) compacts its own messages. `codex` gets it as `-c model_context_window=<n>`; `claude` has no documented option, so there it caps Smithy's display and compaction only. |
| `context.limit_providers` | unset | Per agent or API provider, `name=size` comma separated: `claude=200k,api:openrouter=400k` (an API provider matches as `api:<name>` or `<name>`). Overrides `context.limit`. |
| `context.limit_models` | unset | Per model id, `model=size` comma separated: `claude-opus-4-1=600k`. Overrides `context.limit_providers` and `context.limit`; the narrowest level set wins, and `/context` shows which one did. |
| `roles.main` | (empty) | Model chain for new sessions: `<agent>:<model>` entries, the first is the primary, the rest take over on a usage limit, a quota or an auth error. Its primary follows `session.agent` and `session.model`. |
| `roles.btw` | (empty) | The same chain for `/btw` side questions; `session` is the session's own agent and model. Empty: `btw.model`, else `session`. |
| `provider.<name>.url` | (empty) | Base URL of a custom provider; its key goes in `smithy auth set provider-<name>`, never a setting. See [roster.md](roster.md#custom-providers). |
| `provider.<name>.protocol` | (empty) | `openai` or `anthropic`: the provider is an API agent, `api:<name>/<model>`. Empty: a claude CLI gateway. Every `provider.*` key is read only from your own settings file, never a repo's. |
| `provider.<name>.models` | (empty) | Comma list of models to offer when the provider's `/models` lists none. |
| `usage.interval` | `5` | Minutes between two runs of a usage script (`~/.smithy/usage/`, [usage scripts](usage-scripts.md)) while a client shows usage; 1 to 1440. Your own settings only. |
| `usage.timeout` | `20` | Seconds a usage script may run before the daemon stops it; 1 to 120. |
| `usage.<name>.provider` | the script's name | The provider whose stored key the usage script `<name>` gets (`SMITHY_API_KEY`); it gets no other key. |
| `usage.<name>.agent` | `api:<provider>` | The agent the script's report shows as in the status bar and on the Usage page. |
| `session.goal_max_turns` | `10` | Turns the daemon sends on its own toward a session's `/goal` before it stops and leaves it to you. |
| `session.goal_max_cost` | `5` | USD of reported agent cost a `/goal` loop may spend before it stops (unknown cost counts as 0); `0` is no cap. |
| `session.auto_compact` | `false` | Summarize older conversation automatically when context usage reaches `session.auto_compact_percent`; the full transcript stays readable. Off, a fixed safety net still compacts at 95% of the window so a turn never reaches the hard limit. The window is the model's, or `context.limit` when it caps it; every harness (CLI sessions, API sessions, the `smithy agent` API helper) uses the same rule. |
| `session.auto_compact_percent` | `90` | How full the context window gets before auto-compaction starts: `50`, `60`, `70`, `80` or `90` (a selector in the settings; other values are refused). Only used with `session.auto_compact` on. |
| `session.idle_compact` | `30m` | `off`, or a number of minutes (`15m`, `30m`, `40`): the daemon compacts a conversation once neither you nor the agent wrote in it for that long, as `/compact` would. Never while a turn runs or a question waits on you, and not again until there is new activity. The full transcript stays readable. |
| `sessions.auto_archive` | `off` | `off`, or a number of days (`30d` or `30`): the daemon archives a session idle longer than that, checked every 15 minutes; a running one or one waiting on a decision never is. Archived sessions stay searchable and restorable ([Storage](#storage)). |
| `git.verify_signatures` | `off` | Checks commit signatures where Smithy pulls: when `smithy cleanup` fast-forwards the local base branch (`main`) to `origin`. `warn` names the new commits that are not validly signed (unsigned, bad, expired, revoked or not checkable; a good signature from an untrusted key counts as signed) and still fast-forwards; `require` names them and leaves the local branch where it was. `off`: no check. See any range with `smithy commit signatures`. Installs no git hooks. |
| `kit.mcp` | `true` | `false` stops giving driven CLIs smithy's own MCP server (`smithy mcp`). Toggled by `/skills` in the TUI and the web Setup screen. |
| `kit.skills` | (empty) | Comma list of installed skills (smithy's, then `~/.agents/skills` and `~/.smithy/skills`) linked into every driven CLI that takes skills (claude, codex, opencode, pi). Toggled by `/skills`. |
| `kit.skills_off` | (empty) | Comma list of skills that the claude, codex and opencode sessions smithy starts leave out, by name, wherever they come from. No skill file is touched. Read from your user settings only. The web Skills page switches them ([docs](apps.md#skills)). |
| `ui.splash` | `true` | `false` skips the short wordmark animation when `smithy` opens; it never plays without a terminal, color or motion, or under 80×24, and any key skips it. |
| `ui.agent_tabs` | `false` | `true` shows the open sessions as tabs under the chat header; `false` puts an `agents N` chip in the header that opens the agents panel (`tab`, `/agents`). Shown as "Show agent tabs" in `/config`. |
| `ui.theme` | `steel` | Color theme the TUI and web share: `steel`, `frost`, `plum`, `moss`, `dune`, `dusk`, `rose`, `flexoki` or `tinta`. `/theme` in the TUI and the web palette set it. |
| `ui.transparency` | `auto` | The desktop app's translucent window ground over the system material (Settings > Appearance > Translucent window): `auto` (on for macOS, off elsewhere), `on` or `off`; never on Linux or with the system's Reduce transparency. |
| `ui.home_art` | `random` | Home background in the desktop app: `random` (one of 20 public-domain paintings, picked per launch, never the last one twice), `0` to `19` for one painting, or `off`. A browser, and the app when it is `off`, draws a generated dot pattern instead (no image). Credits: `apps/desktop/src-tauri/resources/art/CREDITS`. |
| `ui.transparency_level` | `75` | How solid the translucent window's tint over the desktop is (Settings > Appearance > Transparency), `40` to `95` percent; lower lets more of the desktop through. Under 75 text on the bar can fall below 4.5:1 over a white or black desktop. |
| `ui.home_art_vis` | `60` | How strongly the Home background shows (the painting or the dot pattern), `0` to `100`. |
| `ui.voice` | (empty) | The voice read aloud uses in the web and desktop app: a voice name the browser lists, or empty for the system's default. Settings > Appearance > Read-aloud voice lists the voices. |
| `ui.reduce_motion` | `false` | `true` draws every `smithy` and `smithy stats` frame still: no splash, shimmer or sliding bars (like `SMITHY_REDUCE_MOTION`). |
| `ui.sounds` | `true` | `false` turns every sound of the web and desktop app off ([docs](apps.md#sounds)). |
| `ui.sounds_needs`, `ui.sounds_done`, `ui.sounds_failed`, `ui.sounds_bot` | `true` | A short sound when something needs you, when something finishes, when something fails, and when a bot answers. |
| `ui.sounds_volume` | `50` | How loud the sounds are, `0` to `100`. |
| `git.branch` | `{type}/{key}-{slug}` | Branch names (`smithy names`); e.g. `agent/{key}-{slug}`. |
| `git.worktree` | `{parent}/worktrees/{repo}-{branch}` | Where worktrees go. |
| `git.worktree_auto_remove` | `false` | `true`: the daemon removes a project's worktree once its PR merged, when it is clean, unlocked and no session works in it ([Storage](#storage)). |
| `watch.events` / `watch.every` / `watch.max` | `checks,merged,closed,conflict,review,comment,push,new,updated` / `30` / `50` | What wakes a waiting agent on `pr:` and list targets (`actions`, `base` and `alerts` always report), seconds between polls, minutes before a heartbeat. |

## You

What smithy knows of the people it talks with. It asks you once, before the first Home; every question
can be skipped. Change it in Settings > You, in the You tab of `/config`, with `smithy config set you.name <name>`,
or by saying it in any conversation ("call me Sam", "be shorter"): the agent saves it with its tool `person`.

| Setting | What it is |
|---|---|
| `you.name` | What to call you |
| `you.language` | The language of the answers; empty: the one you write in |
| `you.talk` | `short`, `warm`, `why` (explains the reason) or `challenge` (says what is wrong with an idea first); empty: smithy's own way |
| `you.words` | How you like to be talked to, in your own words |
| `you.work` | What you work on |
| `you.accounts` | Your accounts in chat apps, as `discord:<user id>`. The only person a channel hears is added by itself |
| `people` | What the other people of your channels asked for, by account |

- **Who is told.** Every conversation, with any agent: a short note goes in front of your message when it is
  new, when it changed, when somebody else writes, and again every 40 messages. The system prompt stays the
  same, so the provider's cache keeps working. A change applies from your next message. Code sessions get
  it too, and the note says that code, files and commits stay as they are. Children, workers and workflows do not.
- **Several people in a channel.** Each has their own name and way; nobody is called by yours.
- **Asking.** A bot that talks with somebody it has no name for asks one time, after answering, and never again.
- **Your data.** It stays in `~/.smithy/config.json`, readable by your user only. A repo cannot set it, `config_get`,
  read-only devices and the logs do not show it. It goes to the models you use, as part of your messages. The tool saves only
  words that the person wrote in that message, so a page or a file cannot leave an instruction there.
- **Deleting it.** Settings > You > Forget me, "forget what you know about me" in a conversation, or
  `smithy config unset you`. What was already said stays in its conversations.

## Chat channels

`connect.channels` lists the chat channels the daemon serves. Add, edit, test and remove them in
`/channels` in the TUI or in Settings → Channels on the web, from the daemon's own machine. The list is
in `~/.smithy/config.json`, so `smithy config set connect.channels '[…]'` and your editor work too. A
change counts in a few seconds without a restart: open threads and running sessions stay.

```json
{"connect": {"channels": [
  {"name": "shop", "app": "discord", "channel": "600600600", "mode": "chat",
   "project": "~/code/shop", "users": ["5"]},
  {"name": "alerts", "app": "discord", "channel": "500500500", "mode": "notify",
   "kinds": ["blocked", "decision"], "users": ["5"]},
  {"name": "support", "app": "slack", "channel": "C0123456", "mode": "chat", "trigger": "tag",
   "prompt": "Answer in two sentences.", "users": ["U1"]},
  {"name": "client b", "app": "telegram", "bot": "clientb", "channel": "-1001234567890",
   "mode": "chat", "users": ["5"]}
]}}
```

| Field | Values | Meaning |
|---|---|---|
| `name` | text, required | What `/channels` and Settings call it; no two alike. |
| `app` | `telegram`, `slack`, `discord` | The chat app. |
| `channel` | id in quotes, required | The channel (Slack `C…`, Discord id) or Telegram supergroup id. `<group>/<topic>` (`-100…/77`) is one topic of a Telegram group: Telegram has no threads inside a topic, so all of it is one conversation, and what a routine says goes there too. Discord channels may be on different servers; the bot must be in each. |
| `mode` | `notify`, `chat` | `notify` only sends. In `chat` a message starts a conversation with [a bot](autonomous.md#a-bot-in-a-chat) in a thread. |
| `trigger` | `all`, `tag` | Which messages count: all, or only those with `#smithy`, starting with `smithy:` or mentioning the bot. Unset, `all`. With `tag` anything else is dropped before a model sees it; replies in a thread smithy opened need no tag. |
| `project` | full folder path or `~/…` | Where its sessions start. Unset, the default project. |
| `users` | list of user ids | Who is heard there. Unset or empty, nobody. |
| `kinds` | list of `notify.kinds`, `pr_merged`, `ci_red`, `report` | Alerts it gets. Unset, a `notify` channel gets those of `notify.kinds` or, while that is unset too, its default ones plus `pr_merged` and `ci_red`; a chat channel gets only what its own sessions send. |
| `prompt` | text, up to 4000 characters | Instructions for the sessions of a `chat` channel, besides those of its bot. It grants no permission. |
| `as` | name of a [bot file](#bots) | Which bot answers in a `chat` channel. Unset, `smithy`. |
| `bot` | name, up to 32 lowercase letters, digits, `-` and `_` | Which of the app's bots it uses. Unset, `default`. See [Several bots](#several-bots). |

An entry with a mistake is off and says why in `/channels`; the others keep working. A channel with a
`project`, a `prompt` or an `as` always runs on the server that has the bot, whatever `/server` says.

### Several bots

A bot is a connection with a token of its own. The app's first bot is `default`; any other has a name,
which its channels give in `bot`. The channel form asks for the token, or set it in a terminal:

| Bot | Telegram | Discord | Slack (both) |
|---|---|---|---|
| `default` | `smithy auth set telegram` | `smithy auth set discord` | `smithy auth set slack` and `slack_app` |
| `clientb` | `smithy auth set telegram:clientb` | `smithy auth set discord:clientb` | `smithy auth set slack:clientb` and `slack_app:clientb` |

Tokens stay in the key store: never in the config, never shown again, and not passed to agents. Only
the default bot's may come from an environment variable. A missing, repeated or refused token turns off that bot's
channels alone, each with the reason; a refused one is tried again every minute.

One bot can serve many channels, and one channel can have several bots (an entry for each). There,
one bot answers:

1. A message that mentions a bot goes to that bot. One that mentions only somebody else goes to none.
2. A reply to a question goes to the bot that asked. A message in a thread goes to the bot that
   opened it; another bot can be called in with a mention and does not take the thread over.
3. Anything else (`#smithy`, `smithy:` or no tag) goes to the first channel in the list that is on,
   has the sender in `users` and whose `trigger` lets it in.

Messages from bots are never heard, smithy's own included. A bot asks another one [inside smithy](autonomous.md#a-bot-in-a-chat) and not by writing in its channel.

### Bots

Who answers in a chat channel is a bot, and a bot is a file: `~/.smithy/bots/<name>.md`, a short header
and its instructions. Two come with smithy, and a file of yours with the same name replaces one:

- `smithy` talks, builds what you ask for on a branch, shows it and merges it.
- `ideas` turns a loose idea into clear issues that wait for your approval, and builds nothing. Put it in a
  channel with `"as": "ideas"`.

Any other bot needs no code: write its file and name it in the channel's `as`. This one only reviews:

```markdown
---
about: Reviews the pull requests people paste here.
model: claude:opus
skills: code-review
---
You review pull requests. Read the change and the code around it, and say what would break, the worst
first, with the file and line. When there is nothing, say so in one line. Change nothing yourself.
```

**What differs from one bot to another** is all in its file, and there is no other place: its instructions (the text),
what it runs on (`model` or `role`, `effort`), the skills it gets, and what it does without asking (`autonomy`). Which
[apps](apps.md) it may use is set for each app. The tools are the same for every bot, and so are the limits. A coding
session has none of this: no bot, your own instructions, and the model you pick. How you look at them is no setting
of the bot: every screen shows the same conversations, and one that was started with a bot is in the list of sessions
like the others.

| Header | Values | Meaning |
|---|---|---|
| `about` | text | What it is for. |
| `model` | `<agent>` or `<agent>:<model>` | What it runs on. Unset, the model of new sessions. |
| `role` | a role of the [roster](autonomous.md) | Instead of `model`: the cheapest model of the roster with that role. |
| `effort` | as in `agent.effort` | Its effort. |
| `skills` | installed skills, separated by commas | Linked into its sessions, besides those of `kit.skills`. |
| `autonomy` | `auto`, `manual` | `auto` merges by itself what it built and turns its own routines on. `manual` asks with a button. Unset, it follows the mode you choose in the chat (`auto.merge`: `main` is auto). |
| `face` | `shape-color-hair-eyes-mouth-extra` | Its face in the web and desktop app, one word for each part: `round-iris-none-dots-smile-none`. The page where you make a bot shows every part, and a part that does not exist is an error that lists the ones there are. The older names (`chuckle`, `drowsy`, `giddy`, `oops`, `peeking`, `pout`, `smirk`, `wink`) stay valid. Unset, its name gives it one, with a shape and a colour that no other bot has while there are any left. |

**From a chat.** Ask a bot for a new one, or it proposes one when the same kind of work keeps coming up. A
button shows its name, what it is for, where it answers, whether it merges by itself and how its instructions
begin (the whole file comes along when they are long). Nothing is written before somebody presses it. The new
bot can go without a channel, take one where `smithy` answers now, or get a new one: a text channel on
Discord, a public channel on Slack, a topic of the group on Telegram. A channel made this way has one bot. The new one is on
the same server, workspace or group as the conversation, with its project and its `users` plus the person who
pressed the button. On Discord it goes in the same category and takes that category's permissions, so check who
can read it. Making one takes a permission that nothing else needs:

| App | To make a channel |
|---|---|
| Discord | **Manage Channels** for the bot, on the server or in that category. |
| Slack | The bot scope `channels:manage`; install the app again after adding it. It also invites the person who asked. |
| Telegram | Topics on in the group, and the bot an admin with **Manage Topics**, the same as for its threads. |

Without it the bot is created with no channel, and the conversation says what is missing.

The web and desktop app list them in the row at the top and on the Bots page, with what each one is doing. The
page also creates bots, with a channel there is or a new one, and writes and deletes their files. A deleted
bot's file goes to `~/.smithy/bots/archived/`: move it back and the bot is there again, with its conversations.
To give a bot another name, write a new one: the name is what channels, routines and conversations know it by.

In the TUI, `tab` opens the sessions and `tab` again the bots, each with its state, what it said last and how much of
it is new; `/bots` goes there directly. `enter` talks with a bot, `n` starts a new topic with it and `→` shows its
conversations, routines and settings. The panel opens again on the view you left it on.

A bot needs no chat app. In the web and desktop app, pick it in the row at the top, or in "To" on the home screen,
and write: the conversation goes on until you start a new topic. It has the same tools and rules there as in a
channel, and a routine you ask for there answers there. Conversations are never copied from one place to
another: a Discord thread is one, and the conversation in the app is another.

The header may be left out. A mistake in it is said in the chat when somebody writes to the bot. A change
counts for new threads; a running one keeps the instructions it started with, but its skills and autonomy
are read each time.

What a bot may not do is in code, not in its file. A merge goes through the tool `merge`: smithy reads the
pull request on GitHub and refuses it while a check fails or still runs, when it comes from a fork, or when
it changed after you were asked. A project with no checks at all can be merged, and the question or the
answer says so. `gh pr merge` and `smithy pr merge` in a bot's session are turned away to that tool. This stops a mistake, not an
agent set on getting around it: for that, protect the branch on GitHub.

### Channels from older settings

`connect.<app>.notify`, `connect.<app>.chat` and the single keys before them still make channels, and
`/channels` lists them with the setting they come from. Nothing rewrites them on its own:

- Editing one adds an entry to `connect.channels`, which goes before the setting. A Telegram alerts
  channel then stops taking `/server` messages: make it a `chat` channel for those.
- Moving it to another place, or removing it, also removes the setting that named the old place. The
  question before a removal names it.
- `connect.<app>.notify` set to `none` sends that app's alerts nowhere. smithy writes it when a removed
  alerts channel would otherwise hand its alerts to the chat channel.
- Threads are kept: add the channel again and its conversations go on.

## Storage

Settings > Storage in the web and desktop app, `/storage` in the TUI and `smithy storage` show
what smithy keeps in its home by kind (sessions, archived sessions, plans, `smithy.db`, memory,
logs, caches, binaries) and free it:

- `smithy storage clean sessions --days 30` deletes archived sessions older than 30 days; `clean
  vacuum`, `clean logs` and `clean caches` shrink the database and clear logs and caches;
- `smithy storage worktrees` lists each known project's linked worktrees with size, branch, PR,
  dirty and merged; `smithy storage worktrees rm <path>` or `worktrees merged` deletes one, or every merged clean one. A dirty one
  needs `--force` with `--yes`; a busy or locked one is never removed.

`sessions.auto_archive` and `git.worktree_auto_remove` do the archiving and the worktree removal on
their own.

## System prompt

Every chat agent the daemon runs gets a short system prompt about smithy: its tools, its commands
and whether code mode is on. The default ships inside the binary (`apps/cli/internal/surface/daemon/prompt.md`).
Write your own text to `~/.smithy/prompt.md` (`$SMITHY_HOME/prompt.md`) and it replaces that
default from the next turn on; the code-mode line is still added after it. A blank file or no
file keeps the default. The System prompt row in the web settings shows
the path and whether the override is active.

## GitHub access

smithy reaches GitHub (open, merge, verify and watch PRs, read CI runs) in one of three modes;
`smithy doctor` says which one it found:

| Mode | When | What works |
|---|---|---|
| `gh` | the GitHub CLI is installed (and signed in, or no token is set) | everything; the best experience |
| `token` | no gh (or gh signed out) and `GH_TOKEN` or `GITHUB_TOKEN` is set | everything, over the GitHub REST/GraphQL API; owner/repo come from the `origin` remote |
| `none` | neither | git only: `smithy pr create` pushes and prints the compare URL to open the PR by hand (a non-GitHub `origin` exits 3: no PR opened, branch not pushed); `pr merge`, `pr-state`, `verify` and `wait` on PRs exit with "needs the GitHub CLI or GH_TOKEN" |

The token goes only in the `Authorization` header to `api.github.com`, or to `https://<GH_HOST>/api/v3`
when `GH_HOST` names a GitHub Enterprise host; it is never printed, logged or written to receipts.
`smithy pr merge <pr> [--rebase|--merge|--squash]` merges through whichever mode is active, so
skills don't need to call `gh pr merge` themselves. It refuses a PR whose checks aren't green:
no checks yet, only skipped ones, a required check missing or a push under 90s old. The one
exception is a repo with `ci.none` on: there a fresh passing test receipt for the PR's head
commit counts as green, and without one the PR stays pending.

## Webhooks

GitHub and Linear can tell the daemon about changes instead of the daemon asking. Each
delivery is checked against a secret you set once, and then pushed to the live channel
(ADR 0018) on `gh/<owner>/<repo>` or `linear/<team>`. It also makes the next tend check and link
refresh happen right away.

| Source | Endpoint | Secret (`smithy auth set …`) | Check |
|---|---|---|---|
| GitHub | `POST /v1/hooks/github` | `github_webhook` | `X-Hub-Signature-256` (HMAC-SHA256 of the body) |
| Linear | `POST /v1/hooks/linear` | `linear_webhook` | `Linear-Signature` (hex HMAC-SHA256 of the body) and a `webhookTimestamp` under a minute old |

Without a secret, the endpoint answers 404, and a bad signature gets 401.

- **On a laptop**, set `webhooks.github_forward` and install the gh extension
  (`gh extension install cli/gh-webhook`). The daemon then runs `gh webhook forward` for each
  repo and restarts it if it stops. gh needs the secret on its command line, so other local
  users can see it in the process list. Use a secret only for this.
- **For Linear**, or GitHub without gh, point the webhook at a public URL that reaches the
  daemon, for example `tailscale funnel`. Give it the same secret.

While deliveries arrive (the last verified one under 6 hours old), polling becomes a slow
safety net: tend checks PRs every 30 minutes instead of every 2, and session links refresh
every 10 minutes. With no webhook set up, polling stays as it is.

## Repo rules as checks

`smithy rules` reads a repo's `AGENTS.md`, `CLAUDE.md` and the files inside the repo they import with
`@path`, and lists each rule with its file and line: what command can check it, or why none can. It
uses no model. `--json` prints the same for scripts.

| Kind | Rules it reads | Check |
|---|---|---|
| Tests, lint, type check | "Run `make test` before pushing", "`npm run lint` must pass", "All tests must pass" | the command in the rule or, when it names none, the one `smithy stack` finds; it must exist in the repo (a package.json script, a Makefile target, a tracked script, a known tool) |
| Forbidden edits | "Never edit `CHANGELOG.md`", "`vendor/` must not be changed" | no new commit changes or deletes those files; new files pass |
| Dependencies | "Go standard library only", "Allowed dependencies: `a`, `b`" | direct requires in go.mod, or `dependencies` in package.json |
| Signed commits | "Commits must be signed" | each new commit has a signature; whose key made it is not checked |

A rule with a condition ("after an API change"), an exception, a negation or any word the matcher
doesn't know is listed as not checkable. So are files a tool regenerates, lockfiles included: a diff
doesn't show who changed them.

`smithy rules --ci` proposes `.github/workflows/smithy-rules.yml`, which runs the checks on pull
requests with a read-only token and no secrets. `--hook` proposes `.githooks/pre-push`; use both for
both, and `--only AGENTS.md:12,AGENTS.md:15` to pick rules. It prints the files, asks, then opens a PR
from a new branch; your files, index and git settings stay as they are. Without a terminal it needs
`--yes`, and in an agent's shell it only previews. It stops when the workflow or hook exists, when
the repo or your clone already has hooks, and when a file it read the rules from differs from the
PR's base. Each clone turns the hook on with `git config core.hooksPath .githooks`. The hook's test,
lint and type check commands run on your working folder, not on a clean copy of the commits.

## Hooks (all optional)

| Hook | Harness | Does |
|---|---|---|
| `skills/smelt/scripts/smithy guard-tests` | any with a pre-edit hook | Blocks test-file edits during TDD's green phase. |
