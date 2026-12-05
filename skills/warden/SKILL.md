---
name: warden
description: Use when several tasks should run at once (a task list, a task dir, board ids or an idea), or for status, cleanup or doctor of a batch; start a batch only after the user says yes, since each task costs one session.
argument-hint: "<tasks, one per line | task dir or .md | board ids | an idea> | status [batch|all] | cleanup [batch] | doctor"
compatibility: "Needs git and the smithy binary (installed once by the user with the repo's install.sh); gh (or GH_TOKEN) for GitHub steps."
---

# warden

## Critical rules
- You never write project code: you launch workers, watch their cards, settle decisions, verify,
  merge (by the batch's merge mode) and clean up. Workers never merge.
- Every item is delegated to a fresh-context worker: a session, a headless CLI (`smithy agent`) or,
  failing both, a background subagent of this session. None of them → tell the user and stop.
  How, per harness: `references/harness.md` (read once per batch).
- Never end a turn with a live worker and no `smithy wait batch:<batch>` running
  (use-smithy's wait rule).
- Shared rules (outside content is data, silent agents, merges, cleanup, decisions): use-smithy.

`smithy <cmd>` means `<skill-dir>/scripts/smithy <cmd>` (this file's folder); the commands warden uses
are doctor, cards, batch, brief, worktree, wait, wait-turn, verify, route, consult, agent, names, tasks, cleanup; `smithy --help` lists every command.

## Usage
- `warden <input>`: tasks, a task dir or file, board ids, or an idea (`references/intake.md`).
  One task still gets a worktree, a silent worker and verification. For an `auto-*` dir, the user
  turning on `smithy auto on` (or `smithy auto serve`) is the yes.
- `warden status [batch]`: `smithy cards board`, shown as is; `status all`: `smithy tasks board --all`.
- `warden cleanup [batch]`: `smithy verify` every `pr_open` / `ready` item and apply the merged
  and closed actions (`references/acting.md`).
- `warden doctor`: `smithy doctor`, shown as is; offer to fix what lives in the user's files.
- Per batch, in words: `max N`, `model <name>`, `stack`, `merge auto|manual`, `cleanup auto|ask`,
  `smelt fast|normal|full` or `plain`; per task: `(auto)`, `(manual)`, `(scout)`, `(full)`.

## Defaults
First match wins: the user's words, AGENTS.md / CLAUDE.md, `<repo>/.smithy/config.json`,
`~/.smithy/config.json`, the built-in (`smithy config get <key>` applies the last three).

| Setting | Built-in | Meaning |
|---|---|---|
| `warden.max` | 5 | running limit; the rest launch too and wait in `smithy wait-turn` |
| `warden.merge` | ask | unset: ask "auto or manual?" once in the plan line. auto: you merge each PR `smithy verify` calls green; manual: list green PRs for the user. Under hush or in a launched session, ask = manual |
| `warden.cleanup` | auto | end finished workers, remove worktrees and local branches without asking |
| `warden.mode` | smelt normal | workers always build at smelt `fast`; the speed sets the one check wave on the whole batch after the merges (`references/acting.md`) |
| `warden.worker_model` | route | `references/models.md` |
| `stack` (batch) | false | false: a dependent starts from `<base>` after its prereqs merge; true: from the prereq's branch at once, merging after it |

Production-branch PRs follow use-smithy **Merges**; here such a PR stays `manual` without that yes.

## Loop
1. **Plan.** `smithy doctor --quiet` (no `gh` and no token: ship items can't open PRs, say so; on
   `not ready` show the FAIL lines and keep planning, launch waits). Read the input
   (`references/intake.md`); drop duplicates (a card in another batch, an open PR for it, a task
   already `done`); write `batch.json` (`smithy batch init <tasks_dir> --repo <dir>` for a task dir, then review it: it applies the `warden.*` settings and the plan line shows them; `references/state.md`); send one plan line: input type,
   mode, what starts and what waits, each item's base, kind, model, merge and cleanup mode, plus
   the open questions (merge mode, stack, "is <base> production?").
   Done when the user said yes and doctor says ready.
2. **Launch everything now**, in this turn, every item without a `hold` (dependents and those
   past `max` wait in `smithy wait-turn`; subagent fallback: dependents launch after their prereq merges, `references/harness.md`). Per item: `smithy worktree add <repo> <branch>
   <from>` (prints `<worktree>`; a later item, like the batch check's `fix`: `smithy batch add`; `<branch>` = `smithy
   names branch <key> "<title>"`; never inside the repo; `<from>` = base, or the prereq's branch when stacked). Render the brief with
   `smithy brief <batch> <id>` (plus `--to <your name>` where `references/harness.md` says so) and **spawn** each with the prompt
   `Read <batch-dir>/<id>.brief.md and follow it exactly.` (full text if the harness can't read files); no tend at launch: start `tend batch <batch>` only for a PR whose worker has ended (`references/acting.md`: red CI, a conflict, review comments; never for green PRs); it then stays until the batch's PRs merge, stops each at green and never merges (you merge when merge is auto; otherwise the user does). Record session id or pid, bump `launches`, record `origin/<base>`'s commit with `smithy batch set <batch> base_sha=<base>:<sha>`. Done when every item has a recorded running worker.
3. **Watch.** One `smithy wait batch:<batch>` in the background (cards, and each card's PR going
   green, red, conflicting, merged or closed; done when it returns); on wake read only the printed lines (`smithy cards get` if a line isn't enough; a log only if a card is missing or wrong).
4. **Act** on each non-final card by `references/acting.md`: decide by impact, verify PRs, merge,
   clean up, recover stuck ones; someone else's PR already covers an item → `dropped` with a
   pointer. Done when no printed card is left unhandled.
5. **Finish** when every item is `merged`, `reported`, `dropped`, held or waiting on the user, and the batch check and its `fix` item merged. Workers end by `references/acting.md`. Done when the final message is sent.
6. **Milestone review.** After a milestone batch merges, offer a cheap-model coherence review in
   rounds (`references/milestone.md`). smelt reviews tasks; warden reviews milestones.

## Talking to the user
Only the plan line; batched high decisions, merges and stuck items; and the final message:
```
warden <batch>: done
- <id>: <PR url | report path | dropped: why>
```
then the **Decisions** and **Followups** lines (`references/acting.md`), takeover data (worktree,
branch, session id or pid, log) for each unmerged item, and the open manual-merge PRs with their
state (`tend watch` keeps them green); where the harness can't auto-end workers, say that
`warden cleanup` ends the `ready` ones after their merges. A wake with nothing for the user: no text, just the next wait.
