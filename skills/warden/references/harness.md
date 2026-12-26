# Harness adapters

The only file in these skills that names vendor tools. The loop uses the operations below;
`smithy harness` prints the adapter (`any`, `cli` or `desktop`). If you clearly have tools it
didn't detect, use the matching row. State lives in the batch dir and git, so any harness can
pick up a batch. Always render the brief (`smithy brief <batch> <id>`, writing `<batch-dir>/<id>.brief.md`)
before spawning: a respawn reuses it; a relaunch renders it again (`references/acting.md`, stuck).

## Default: any harness

| Operation | How |
|---|---|
| **spawn** worker | `smithy agent --bg [--model <m>] --cwd <worktree> --log <batch-dir>/<id>.log <batch-dir>/<id>.brief.md` (writes the card as `working` with the worker's pid; a worker that dies before reporting turns it `failed`). `<m>`: the roster id `smithy route` printed, a tier, or a model's name in its CLI |
| **tell** worker | append to `<batch-dir>/<id>.inbox.md`, then respawn it in the same worktree |
| **wake** warden | `smithy wait batch:<batch>` as a background job; if the harness can't wake on exit, in the foreground (returns within `--max` minutes) |
| **end** worker | `kill <pid>` if alive |
| auto-end on PR close | none: the final message says to run warden cleanup |
| worker closing line | the card's `note` |
| **channel line** (the brief's `{{channel}}`) | "Put it in the card's note." |
| **subagent** (short read-only job, or a fallback worker) | the harness's own subagent tool; none: `smithy agent --readonly [--model <m>] <prompt-file>` for a read-only job (no worker fallback: tell the user and stop) |

`smithy agent` picks the installed CLI (`AGENT_CLI`, or `AGENT_CMD` for any other command, with no
unattended flags added) and adds its unattended flags. Workers get `WARDEN_HARNESS` set.
Headless workers are one-shot and can't receive messages mid-run:
- A worker that needs a decision writes its card and exits. To answer, append to
  `<id>.inbox.md` and respawn; the brief's relaunch line ("Read <id>.inbox.md first") continues
  from what exists.
- Record `pid` and `log` in the item; `kill -0 <pid>` tells if it is alive. A dead pid with a
  non-final card is `stuck`.
- No PR auto-fix: on each wake `smithy verify` the `pr_open` items; a red one follows
  `references/acting.md` (verify): tend when installed, else respawn with "fix CI on <pr>" in its inbox.

## Subagent workers (fallback)

When **spawn** is refused and no headless CLI is signed in (`smithy agent --bg` fails at start),
run each worker as a background subagent of this session with the prompt `Read
<batch-dir>/<id>.brief.md and follow it exactly.` Cards stay the channel; **tell** is a message to that subagent, **end** its stop.
Workers die with this session: doctor prints `workers: subagent fallback; they end with this
session`; put it in the plan line. A launched session (no user turn, `start_session` refused) uses this fallback too. Such a worker can't be woken from the
background, so render its brief with `smithy brief <batch> <id> --subagent` (wait-turn in the foreground). A subagent
returning is the wake: read its card then, no `smithy wait batch:` needed.
Unless `stack`, launch only items whose prereqs have merged; launch a dependent when `smithy wait` reports its
prereq merged, never parked in a wait loop that burns tokens. Session and headless workers keep
launch-all.

## Per-harness details

| Harness | spawn · tell · end | wake | channel line | Notes |
|---|---|---|---|---|
| Claude Code CLI | `claude --bg -n "warden <batch> <id>" [--model <m>] "<brief>"` · `SendMessage` to its address · `claude stop <id>` + `claude rm <id>` | `smithy wait` with `run_in_background` | "Send it to the warden with SendMessage, to: <name>." | Your name: `ListAgents` prints "This session is <name>"; render briefs with `smithy brief <batch> <id> --to <name>`. Launch from the workspace root with this session's `--permission-mode`. `claude agents --json` lists workers. Subagent: Agent tool. No PR auto-fix (verify on each wake). Unattended flag: `claude -p --permission-mode auto` |
| Claude Code desktop (optional) | `start_session` · `SendMessage` to its `local_…` id · `archive_session` | `smithy wait` with `run_in_background` | "Put it in the card's note." | Below |

A roster id is `<harness>:<provider>/<model>[#effort]`. These two rows spawn only `claude:` ids, with `<model>` alone as
`<m>`; an id of another harness goes through `smithy agent`, whatever harness you are in.

Every other harness uses the default table; `smithy agent` picks and flags the CLI (`smithy help agent`).
What differs is the wake and the subagent tool:

| Harness | wake | subagents |
|---|---|---|
| OpenCode, DeepSeek Harness (dsh) | resumes on background exit | yes |
| Codex | foreground | `spawn_agent` |
| Cursor | foreground | yes |
| Antigravity CLI, Copilot CLI, Grok Build | foreground | untested |
| Pi | foreground | none: `smithy agent --readonly` |

Qwen Code and FreeHand run as workers only (`AGENT_CLI`); smithy installs no skills there, and FreeHand refuses read-only runs.

### Claude Code desktop

| Rule | Detail |
|---|---|
| Launch only in the user's turn | The app refuses `start_session` in a turn an event started (watcher exit, worker message, CI), and the user approves each launch. So every worker launches in the user's turn and dependents wait in `smithy wait-turn`. |
| Later work | A follow-up item or a third-rung relaunch from an event turn is proposed as a card (`initiation "own_initiative"`, same brief); prefer **tell**. When the user starts it, find its id with `list_sessions {"linked": true}` and record it in `batch.json`. |
| Loading `start_session` | It may be a deferred tool: load it with the harness's tool search first. Can't load it → the subagent fallback above. The plan line says which spawn path is used. |
| `start_session` fields | `initiation "user_asked"`, `context "fresh"`, `use_worktree false`, no `cwd`, `name` = id, `model` = routed model (omit when `-`), `wake_when_done true`, `prompt` = `Read <batch-dir>/<id>.brief.md and follow it exactly.` (full text if the harness can't read files), `background` = the batch goal; all launches in one message; record each session id. |
| Auto-end | The worker turns on the app's auto-archive for its PR; workers still `ready` at finish end when the PR closes. |
| Closing line | the card's note |
| Effort | app sessions take no effort flag: they run at the harness default; say so once. |
