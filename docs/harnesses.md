# Harnesses

Nothing depends on one vendor. Per harness, three things change in daily use:

- how you start a skill;
- how warden starts workers;
- whether a session waiting on a background command resumes on its own. If it doesn't, it waits
  in the foreground.

Unattended runs also differ in their guard, sandbox support and limit detection; see
[autonomous mode](autonomous.md).

| Harness | Skills folder (global) | Start a skill | Warden workers | Resumes after background wait |
|---|---|---|---|---|
| Claude Code desktop | `~/.claude/skills` | `/smelt` | app sessions (`start_session`) | yes |
| Claude Code CLI | `~/.claude/skills` | `/smelt` | `claude --bg` | yes |
| Codex CLI | `~/.agents/skills`, `~/.codex/skills` | `$smelt` | `smithy agent` → `codex exec` | no: foreground watcher |
| OpenCode | `~/.config/opencode/skills`, `~/.agents/skills` | `@smelt` | `smithy agent` → `opencode run --standalone --auto` | yes |
| Pi | `~/.pi/agent/skills`, `~/.agents/skills` | `/skill:smelt` | `smithy agent` → `pi -p` | no: foreground watcher |
| DeepSeek Harness | `~/.dsh/skills`, `~/.agents/skills` | `/smelt` | `smithy agent` → `dsh headless` | yes |
| Antigravity CLI (`agy`) | `~/.gemini/skills`, `~/.agents/skills` | ask: "use smelt" | `smithy agent` → `agy -p` | no: foreground watcher |
| GitHub Copilot CLI | `~/.copilot/skills`, `~/.agents/skills` | ask: "use smelt" | `smithy agent` → `copilot -p` | no: foreground watcher |
| Grok Build | `~/.grok/skills`, `~/.agents/skills` | ask: "use smelt" | `smithy agent` → `grok -p` | no: foreground watcher |
| Cursor CLI | `~/.cursor/skills`, `~/.agents/skills` | `/smelt` | `smithy agent` → `cursor-agent -p` | no: foreground watcher |

Qwen Code and FreeHand run as agents smithy drives (`smithy agent`, chat sessions, roster models);
smithy does not install skills into them.

## Headless workers

`smithy agent` runs workers headless, with each CLI's flags for writing files, running commands
and opening PRs without prompts.

| Variable | Does |
|---|---|
| `AGENT_CLI` | picks the CLI |
| `AGENT_ARGS` | adds flags |
| `AGENT_CMD` | plugs in any other command |
| `AGENT_PROTOCOL=pty` | runs a terminal-only CLI in a pseudo-terminal and takes working, waiting for permission and done from status hooks the CLI posts to `POST /v1/hooks/<task>` on the daemon; the hook token belongs to that one task and stops working when it is done |
| `AGENT_PROTOCOL=acp` | drives Antigravity (`agy acp`), Copilot (`copilot --acp`), Grok (`grok agent stdio`), OpenCode or an ACP `AGENT_CMD` over the Agent Client Protocol: tool calls, permission answers and usage land in smithy's events; under `--profile auto` each permission request is checked against the auto allow-list and anything unclassified is rejected |

### The harness ladder

smithy drives each harness on the best of three rungs it supports, so a new harness needs only the
fields that differ:

| Rung | How | Harnesses |
|---|---|---|
| ACP | the Agent Client Protocol: tool calls, permission answers and usage land in smithy's events | OpenCode, Antigravity, Copilot, Grok, Qwen Code, FreeHand |
| Headless | a one-shot command with JSON output and a resume flag | Claude Code, Codex, Cursor, Pi, DeepSeek Harness |
| PTY with hooks | the CLI in a pseudo-terminal, its status posted by hooks | any terminal-only CLI |

Qwen Code (`qwen`, ACP and `-p`) and FreeHand (`freehand`, ACP and `-p`) join through ACP. FreeHand
has no sandbox or approvals, so smithy refuses read-only runs on it. The Gemini CLI is no longer a
harness (the Gemini API still is a provider, and Antigravity reads `~/.gemini/skills`).

### Continued sessions

A chat keeps one session of the harness from message to message, also after the daemon restarts, so
the harness reads the earlier conversation from its cache instead of getting it again.

| Harness | Continues with | Tried live |
|---|---|---|
| Claude Code | `--resume <id>` | yes |
| OpenCode | `run --session <id>` | yes |
| Codex | `exec resume <id>` | no: only that the command is accepted |
| Any agent over ACP (`acp:<name>`) | `session/resume` or `session/load`, when the agent offers one | yes, with OpenCode |
| Cursor, Pi, DeepSeek Harness, and the ACP harnesses when run without ACP | not yet: the conversation goes in the prompt | |

smithy starts a new session, with the conversation so far in the prompt, when the harness no longer
has the old one, when the agent, model, folder or instructions change, and after a compaction (from
its summary). `smithy agent --log <file>` leaves the id in `<file>.session`, and
`smithy agent --resume <id>` continues it.

Every skill but refine, which only you start, can be run by an agent. Warden and refine are kept out of
implicit invocation: Codex reads `allow_implicit_invocation: false` from their `agents/openai.yaml`. Warden still asks for
your yes before it starts sessions.

## Daemon

The release binary of smithy (`smithy-<os>-<arch>`) adds `smithy daemon`: the
autonomous loop plus a local API any client can follow (a live WebSocket channel, first-answer-wins
decisions). It is the same for every agent CLI; see [autonomous.md](autonomous.md#daemon-harness-build).

## How the skills behave

- **One task list.** smelt and warden share it: `NN-<slug>.md` files with status, blockers and PR,
  kept in the repo or in `~/.smithy/plans/`.
- **Lessons.** After a PR, smelt proposes up to 3 lessons, each citing evidence. What you accept
  lands in `docs/agents/STANDARDS.md` or `scripts/SCRIPTS.md`, which every later session reads
  first. ledger keeps both small, and `smithy drift` flags stale lines.
- **Quiet workers.** Agents work silently and send their questions to the session you talk to.
- **Your repo's conventions.** Commits follow your repo's style, PRs follow your template, and
  branches come from `smithy names branch`. Finished worktrees are always removed.
