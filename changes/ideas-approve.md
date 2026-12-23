### Highlights

- **From an idea in chat to a pull request with one yes.** smithy studies the project and posts one plan with a full spec for every task. Press Approve and it creates the issues, builds them in order and opens the pull request.

### New

- A chat idea gets a short plan with `Approve`, `Manual` and `Cancel`. The whole plan is attached as `plan.md` on Discord and Telegram, posted in the thread on Slack, and shown in the TUI (ctrl+o) and the web app.
- Reply to a plan to change it, up to five times. The new plan has its own buttons and the old ones say they are outdated.
- The plan names the stack it picked, asks for it when neither the idea nor the repo says it, and warns about tools this machine lacks.
- Tasks of an idea are built in the order they depend on each other, also shown as "blocked by" in Linear. Small ideas are one pull request, large ones several.
- The idea's thread says when a pull request is ready, when one was closed without merging, and when a task is blocked, with the reason.

### Fixed

- An issue moves to Done when its pull request is merged, not when it is ready. Until then it waits in the team's review status, or stays in progress when there is none.

### Details

- `smithy auto report` takes a new state, `ready`; `completed --pr` from an agent counts as `ready`, and the loop reports the merge.
- Discord bots invited before this need the Attach Files permission to send `plan.md`; without it the plan is posted as text.
- Tasks of one pull request are merged into a branch `idea/<name>`, so CI has to run on pull requests to it (or set `ci.none`). Nothing but a person merges it into the default branch.
- The spec step (`auto.spec_statuses`) is only for issues written by hand; issues from an idea skip it. Plans that were waiting with yes and no still work as before.
