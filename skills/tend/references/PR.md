# PR recipe

## Loop

Read the state first; a worktree is only for changing code. When a step needs one, use the PR
branch's existing worktree if `git worktree list` shows one. If the branch is checked out in the
user's main checkout, work there only when it is clean and on that branch; otherwise stop with
"needs you" rather than switching it. Else add one at `smithy names worktree <pr-branch>` (never
inside the repo). Then repeat:

0. A PR you or the user didn't author: `gh pr view <pr> --json author`, then read
   `git show origin/<base>:AGENTS.md` (and CLAUDE.md) before touching it.
1. `smithy pr-state <pr>` → `{state, checks, mergeable, review, unresolved, behind, action}`;
   `checks` is `green`, `red`, `pending` or `none`, the same words `smithy wait` and `smithy verify` use;
   `why` says why it isn't green. `none` (no checks yet, or only skipped ones) is never green: its action is `wait`.
2. Do what `action` names (it is the first row below that applies; the rows say how):
   - **merged / closed** (`cleanup`) → stop this PR. Remove the worktree you created, and the branch and
     worktree the launcher names as its own (`smithy cleanup <repo> <branch> [<worktree>]`,
     never forced); report `merged <url>, cleaned <what>` so the launcher can end its sessions.
   - **checks red** (`fix-ci`) → `gh run view <run> --log-failed` when `gh` is installed (else open the failing check's page from the PR). Rerun up to twice (`gh run rerun <run> --failed` when `gh` is installed): passes and no recent commit touches the step → report flaky with the rerun count; else a real failure: hand it to the fix model, failing test first when it is
     a bug, and push the fix. Red again after a second real fix → "needs you".
   - **conflicting or behind base** (`sync-base`) → follow the repo: rebase if its history is linear (no merge
     commits on the base in `git log --merges -5`), else merge the base. A rebase needs a force
     push: `--force-with-lease` only on branches of a warden batch you were given, or of a PR the
     user asked you to tend by name; any other PR (including the user's, from a `watch prs` scope) gets a merge of the base, never a force push. Conflicts you can't resolve from both sides' intent → "needs you".
   - **unresolved review threads** (`answer-review`, human or bot) → smelt's `references/RECEIVING.md` (`smithy skills smelt` prints
     the path of smelt's SKILL.md; the file is in smelt's `references/` beside it). Without smelt: verify each claim, fix
     real in-scope ones test-first and reply with the sha, decline scope creep with one line,
     resolve only threads you fixed. At most 3 bot rounds
     per PR (a person you disagree with twice → "needs you"); the count lives in the card's `review_rounds` (`smithy cards set <batch> <id>
     review_rounds=<n>`); without a card, in `~/.smithy/tend/<owner>-<repo>-<n>.rounds`.
   - **checks pending** (`wait`) → `smithy wait pr:<pr-url>` in the background (foreground where the
     harness can't wake on exit); it returns one line when checks finish, the PR merges or closes,
     or a review lands. Exit 0: read the state again. Exit 4 (heartbeat): wait again, unless it printed `pr <n> no-ci`: then run the suite with
     `smithy receipt run --claim suite -- <suite>` and end `no-ci <url>` (mergeable or not, say which). A repo with no CI sets `ci.none` (`smithy config set --repo ci.none true`): the receipt then makes the PR green. Exit 2 or 3
     (bad target, no gh and no token, or signed out): "needs you". Never sleep-then-check turns.
   - **changes requested or review still required with no open thread, or blocked** (`needs-you`)
     → "needs you <url>: <why>" (a card: `state=blocked`).
   - **green, mergeable, approved or no review required** (`done`) → `green` (`smithy verify` says `draft`
     for a draft PR: report `green (draft)` and leave it a draft). A PR with a warden card (batch input, a `watch prs` PR of a batch, or `--card`): never merge;
     stop at green and update the card only with `smithy cards set <batch> <id> note=<what you fixed>`;
     the warden merges when merge is auto, otherwise the user does. Otherwise merge (`smithy pr merge <pr>`) only as use-smithy's Merges rule allows,
     never a draft; otherwise stop at green (or keep waiting when
     told to stay until merged).
3. Commit fixes with `smithy commit` (style once, one concern per commit). After a merge or
   rebase of the base, `smithy receipt run --claim suite -- <suite>` passes before any push. Push without force
   unless the rebase rule above allows it.

Done when the PR's `action` is `done` (green), `cleanup` (merged or closed) or it was handed
back with "needs you" / a card state, and its end line is written.

## When a PR doesn't get green

Tend fixes red PRs itself; it hands a PR back only when it hits something it must not decide:

| Situation | Card (warden launched you) | Without warden |
|---|---|---|
| Red twice after real fixes, or a conflict it can't resolve safely | `state=blocked note=<why>` | `needs you <url>: <why>` |
| A technical choice inside the PR's scope (which fix, which approach) | use-smithy **Decisions** steps 3-4, noted in the commit or reply; `ESCALATE` → next row | same |
| ESCALATE, the hard floor (use-smithy **Decisions**) | `state=needs_decision` with question, options, recommendation, `impact=high` | `needs you <url>: <question>`; nobody to ask: `blocked: <why>` |
| Another stop-list decision (scope, API, data, security) | use-smithy **Decisions**, noted in the card | `needs you <url>: <question>` while the user can answer, else **Decisions** |
| 3 review rounds used, or a force push it isn't allowed to do | `state=blocked note=<why>` | `needs you <url>: <why>` |
| Green | `state=ready pr=<url> ci=green` | `green <url>` |
| Merged / closed | `state=merged` / `state=dropped` | `merged <url>` / `closed <url>` |

Warden picks the card up on its next wake and escalates it to the user with the others; tend
moves on to the next PR instead of waiting.
