# Chat and TUI

`smithy` opens a chat with any agent CLI. A local daemon runs the sessions; the TUI and the web
are two views of it. For the agent CLIs it can drive, see [Harnesses](harnesses.md).

![How the smithy harness works](harness.svg)

```bash
smithy                 # the chat (starts a background daemon if none runs)
smithy web             # the same daemon in a browser
smithy welcome         # the first-run walk
smithy stop            # stop the background daemon
smithy chat --session <id>   # open one session directly
```

The daemon outlives the chat as `daemon.mode` says: `linger` (default) exits 5m (`daemon.linger`)
after the last client closes, `attached` about 10s after, `persistent` only on `smithy stop`; running
work always holds the exit until it ends. `smithy chat --standalone` runs a private daemon that
stops with the chat. Where the terminal supports it (OSC 7577), a restarted terminal reopens the
chat on the same server and session.

## Layout

A tab strip on top lists this folder's sessions (`+` starts one). On wide terminals a right
sidebar shows the session's title, the context used and its share of the model's window, spend
and linked PRs; `/sidebar` toggles it. Tool calls and thoughts fold into one line such as
"+ 2 commands, 1 thought" that opens on enter or a click; a dim agent · model · time · tok/s line
sits under each answer. An agent's question opens as a card: numbered options, your own words
under Other, several picks when the agent asks for them. An option with a `preview` (markdown:
text, a code fence, a diff or an image link, up to 8 KB) shows it beside the options on the web
and, in the TUI, behind a `◇ preview` mark that opens a popover on hover or when the cursor rests
on it. The ask tool can also send 2 to 4 related `questions` at once: you step through them
("2 of 4"; esc skips one) and the agent gets every answer together, a line per question
(`<question> → <answer>`, or `skipped`). A `!cmd` shows as its own block: the
command, ok or exit N, how long it took and the output, folded after 20 lines.

## Keys

| Key | What it does |
|---|---|
| `enter` | send |
| `shift+enter`, `alt+enter`, `ctrl+j` | new line |
| `/` | every command |
| `@` | attach a file from this folder |
| `tab` | sessions (`a`: every project); again, your [bots](settings.md#bots) |
| `ctrl+k` | palette; `ctrl+k` and `ctrl+l` also redraw the screen |
| `ctrl+l` | agent and model |
| `ctrl+o` | transcript mode: minimal, expandable, verbose |
| `ctrl+n` `ctrl+p`, click a tab | next and previous session tab; click `+` for a new session |
| `enter` during a turn | queue the message (shown under the input, sent when the turn ends); `↑` on an empty input takes the next one back to edit or drop |
| `esc` during a turn | interrupt the turn (`ctrl+c` too; a second `ctrl+c` quits) |
| `ctrl+s` | select mode: the mouse goes to the terminal so you can select and copy text; `ctrl+s` again takes it back. Shift+drag (option+drag in iTerm2 and Terminal.app) selects without it |
| `pgup` `pgdn`, `ctrl+u` `ctrl+d`, wheel | scroll; `home` and `end` jump |
| click | open a tool block or a folded line |
| `1`-`9`, arrows, `enter` | answer the question card; `space` picks several, `esc` later |
| `!cmd` | run a shell command in the session folder; still running after 30s (`shell.background_after`), it moves to a background task |
| `!&cmd` | run it as a background task right away |
| `ctrl+t` | background tasks (`/tasks`): output, `x` stops one |
| `ctrl+v` | attach a clipboard image |
| `esc` | clear the input or close a modal |
| `?` | every key and command |
| `ctrl+c` | quit |

## Commands

| Command | What it does |
|---|---|
| `/new` | start a new session; your next message opens it |
| `/projects` | every project the daemon knows: switch (`enter`), add a folder, remove from the list (`x`) |
| `/sessions`, `/agents` | agents and sessions: open, stop, see what waits on you (in the web, `/agents` opens the Usage page) |
| `/agent [name]` | the agent new sessions start with |
| `/model [name]` | the model of the open session, else new sessions |
| `/effort [off\|low\|medium…]` | reasoning effort: the open session's, else the next session's (`agent.effort`) |
| `/btw <question>` | a side conversation about the open session, answered from its recent messages and changes while the turn goes on; the pane's own input asks follow-ups that keep the side thread (TUI: ctrl+\ or alt+2 focuses it, since macOS terminals send no alt without "Option as Meta"; ctrl+] or alt+1 focuses the left pane, in a split too; enter asks, up/down pick a pair, `a` adds it, esc goes back, ctrl+x closes). Nothing reaches the session unless you add a pair. `btw.model` picks the model: `session` (default) or `<harness>:<model>`, e.g. `claude:haiku` |
| `/handoff [to <agent>] [path]` (TUI and web only) | a subagent (on the `btw` chain, no tools) summarizes the open session into a Markdown file a fresh agent can continue from: goal, state, decisions, files touched, open tasks, next steps and how to verify, with the folder, branch and git status. It goes to `.smithy/handoffs/<date>-<slug>.md` in the session's folder (that folder gets a `.gitignore` of `*`, so handoffs stay local unless you add one by hand), or to a path inside it, and the reply names the file. `to <harness>[:<model>]` (or `api:<provider>/<model>`) then starts a session there in the same folder with the file as its first message and opens it |
| `/import [agent]` | pick a session Claude Code, Codex or OpenCode left on this machine (grouped by harness, with title, folder and age) and continue it in smithy: a session starts in its folder on `agent` (else the usual one; Tab in the TUI cycles it) with a short quoted summary as its first message, and opens. The same as `smithy migrate from` (`smithy migrate` lists and imports from the shell) |
| `/cut` | continue in a new session from the compact summary (made first if there is none) and the messages after it; the old session keeps its history and links to the new one. TUI and web only |
| `/fork [pick]` | a new session with the open one's conversation up to its last message, or the message you pick; the original stays as it was. TUI and web only |
| `/storage` | what smithy keeps on disk: delete old archived sessions, vacuum, clear logs and caches, remove worktrees (see [Storage](settings.md#storage)) |
| `/goal [text\|clear]` | pin a goal on the open session; the daemon continues it until the agent ends a reply with `GOAL MET: <evidence>` or `GOAL BLOCKED: <question>`, or a cap (`session.goal_max_turns`, `session.goal_max_cost`) stops it |
| `/config [filter]`, `/settings` | every setting in one modal, filtered as you type; in the web, `/settings` opens the Settings page |
| `/skills` | skills and MCP injected into every session |
| `/name` or `$name` | run an installed skill on the rest of the line |
| `/theme [steel\|frost\|plum\|moss\|dune\|dusk\|rose\|flexoki\|tinta]` | color theme, shared with the web (`ui.theme`) |
| `/mode [minimal\|expandable\|verbose]` | how much of each turn the transcript shows |
| `/stop` | stop the open session's turn |
| `/refine <rough prompt>` | the refine skill: a few questions, then a structured prompt to copy or start a session with |
| `/connect` | which daemon this chat talks to |
| `/web` | open the web UI |
| `/remote` | reach this daemon from your phone or another machine |
| `/log` | daemon events kept out of the transcript |
| `/set <key> <value>`, `/unset <key>` | change a setting (same as `smithy config set`) |
| `/keys`, `/key rm <service>` | list or remove stored API keys |
| `/serve [on\|off]` | serve mode; off launches nothing new |
| `/tend` | the PRs the daemon tends and their state |
| `/doctor` | `smithy doctor` on the daemon's machine, in a modal: problems with their fix first, then things worth a look, then what is fine |
| `/usage` | tokens in, out and cached, and cost: this session, today, 7 days, all time, per agent and model. Plan limits (the 5 hour and weekly windows from `GET /v1/usage/limits`) show in the web only |
| `/channels [test [name]]` | chat channels and bots: add, edit, test, remove; `test` sends a test message to one or all |
| `/memory` | what agents remember about you and this project: search (`/`), edit (`e`), forget (`x`), and approve (`a`) or reject (`r`) the user memories agents propose ([autonomous.md](autonomous.md#memory)) |
| `/stats` | the forge at a glance, over the last 24 hours, 7 days or 30 days (`p`): Overview, Agents, Incoming, Decisions, Done, Activity, Worktrees, Plans, System, History (`smithy stats` opens it) |
| `/plans` | every plan's spec and tasks, their status and PRs; open a task file (read-only) |
| `/files [path:line]` | the open session's folder, read-only: tree, tabs, ctrl+p jump, ctrl+f search, marks and diffs |
| `/pr` | the open session's branch and PR, read-only: every file's diff, review threads, commits and checks |
| `/commits` | the open session's git history, read-only: graph, refs, author and age, a page at a time; `b` picks a branch or tag, `f` filters by path, `/` by message text; `enter` opens a commit (message, files, diff with the `/pr` keys), `p` goes to its PR, `o` opens a line in `/files`. Clicks and the wheel work in the list |
| `/board [task dir]` | task files by status: move with left/right, open a file or its PR |
| `/chill` | while a turn runs, a calm full-screen forge (TUI: drifting embers at 10 fps; web: embers on a flow field or an ember starfield, paused while the tab is hidden) under one status line: verb, elapsed, tokens, tok/s and how many sessions run. Asks show full size on it and name their session; a session that finishes leaves a quiet card. `↑` replies, `esc` returns, other keys do nothing. Reduced motion holds a still frame |
| `/sidebar` | show or hide the right sidebar |
| `/links`, `/links add <url\|TK-123\|#12>`, `/links rm <n\|url>` | this session's links, live: PRs (state, CI, review), issues (status, assignee) and any URL. A PR or issue URL the agent or you mention, the branch's PR and a Linear id in the branch link themselves. In the modal `enter` opens, `c` copies, `x` removes; in the sidebar a click opens and `×` removes. A PR going red, green, merged or closed posts one line |
| `/workflows` | run workflows and watch them live ([workflows.md](workflows.md)) |
| `/cron` | a workflow or a prompt on time (weekdays at 7:30, every N hours, a cron line) or on an event (webhook, GitHub event, a merged PR, a file change); templates, run now, pause, history with cost ([workflows.md](workflows.md#cron)). |
| `/run <workflow\|template> [input=value]…`, `/run "<prompt>" [--save <name>]` | run something now: a workflow, a template's prompt, or a prompt (a new session; `--save` keeps it as a workflow) |
| `/setup` | every agent, ready or missing, with its fix |
| `/help` | keys and commands |
| `/decisions` | what waits on you: answer each question and approval in turn |
| `/bench` | opens the Bench page of the web UI |
| `/detach` | quit and leave the daemon running |
| `/quit` | leave; a background daemon keeps running |

## Projects

The project is the folder smithy was opened in, resolved to its git root. The status bar names it
(the web app at its top left). Home, `/new` and `tab` list its sessions; the other
projects' are folded (`a` in `tab`, or `a` then enter on home, shows every project). A folder with
no sessions yet works as is: the home says so and lists recent sessions elsewhere.

Every view says its scope in its header:

- **This project, `A` for all projects:** Sessions, Board, Plans, Stats, Decisions (this project's
  first), Memory and Automations. The web has the same switch in each page's header; one choice
  holds for every view. Workflows and cron entries with no folder count in every project.
- **Always this project:** `/files`, `/pr` and `/commits`.
- **Every project, `A` narrows to this one:** Usage. Bench runs belong to no project.
- **Settings:** the user and project tabs, as before.

`/projects` (the Projects page on the web, `#/projects`) lists every project the daemon knows: the
pinned ones (added with a folder browser), folders a TUI on this machine opened, and the folders of
sessions, with session counts and last activity. `enter` switches to one (new chats start there;
`/files`, `/pr` and `/commits` follow), `x` removes one from the list (files are never touched;
opening or adding it again brings it back). Opening a session from another project switches too.

A folder that is no git repo but holds repos one level down (say `~/Codes`) is a parent project:
its repos are listed under it, its sessions include theirs, `/files` shows the whole folder, and
`/pr` and `/commits` first ask which repo (with its branch and changes). Without `.git`, `/files`
shows no marks and `/pr` and `/commits` say the folder is not a git repository.

## Settings

| Setting | Default | Effect |
|---|---|---|
| `ui.theme` | `steel` | `steel`, `frost`, `plum`, `moss`, `dune`, `dusk`, `rose`, `flexoki` or `tinta`, for TUI and web |
| `ui.reduce_motion` | `false` | `true` stills the animations |
| `ui.splash` | `true` | `false` skips the opening animation |
| `daemon.mode` | `linger` | attached (exits with the last window), linger or persistent (until smithy stop) |
| `daemon.linger` | `5m` | with linger: how long the daemon stays after the last window closes |

Set them with `/set` or `smithy config set`. Every setting: [settings.md](settings.md).

## Web

`smithy web` prints the link to the web UI the daemon serves and `smithy web open` opens it; the
token rides in the URL fragment. The browser stays signed in until you sign out in Settings > Devices.
Behind `tailscale serve`, open `https://<machine>.<tailnet>.ts.net/`.
The web does what the TUI does:

- **New session**: pick a project (added with a folder browser on the daemon's machine), the
  agent, its model and effort.
- **Session**: the chat, with `!cmd`, pasted or dropped images and every TUI command
  under `/`; `ctrl+k` opens the palette. Shell commands and questions render as in the TUI.
- The pages, grouped as in the TUI ([GLOSSARY.md](GLOSSARY.md)), each a jump with ⌥⇧ and its number:
  Work: **Sessions** (`1`), **Decisions** (`2`), **Board** (`3`: local task files by status; moving
  a card updates the file), **Plans** (`4`: each plan's spec and tasks, read-only); Watch:
  **Stats** (`5`: the forge at a glance), **Usage** (`6`: agents not set up with the command that
  sets each up, cost, tokens, tok/s and runs per hour as text charts, sessions), **Bench** (`7`:
  runs, comparisons, start a run); Automate: **Automations** (`8`: Workflows and Cron for now,
  [workflows.md](workflows.md)), **Memory** (`9`); Configure: **Settings** (`0`, with the build
  version). On a phone Home, Code, Decisions and Bots sit in a bottom tab bar, and the grid at the top holds the rest.
- The session side panel (only beside a session) shows the session's linked PRs and issues, live; the Usage page has a
  Work section with them. The composer takes `/goal`, `/usage`, `/effort` (also before a session)
  and `/refine`.
- Agents spawned by agents show as a tree in the Team part of the panel beside the chat, at any
  depth, live; the TUI agents panel (`/agents`) draws the same tree.
- **Settings → Models** edits the models (tier, roles, fallbacks), the roles and what each may
  spawn, the limits (spawn depth 1-5, default 3; running agents) and the custom providers. Changes
  keep on Save roster ([roster.md](roster.md)).

Settings in the web match the TUI's: every setting with a typed control, API keys, serve on/off,
doctor, the theme (`ui.theme`) and saved servers (add one with a pairing code, or switch).

Install it as an app: in Chrome use Install, on iOS Safari use Add to Home Screen. The page shell
opens offline; the data needs the daemon.

## Other machines

`smithy chat <url>` or `--server <name>` connects to another daemon. `/remote` shows how to reach
this one. Saved servers: `smithy servers`.
