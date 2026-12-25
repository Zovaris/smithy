# Setup, routines and bots

## Setup

- **Up front** ("use-smithy setup"):
  1. Run `smithy setup status`: what is installed, what is missing or not
     chosen yet, and the command that sets it (`--all` lists every setting).
  2. Ask in one numbered message, each with your recommendation ("yes" accepts all), only what it
     calls unset of `tasks.commit` (true, false), `tasks.ignore` (with `tasks.commit` false: gitignore, exclude)
     and `warden.merge` (auto, manual). No roster: the user runs `smithy onboard`, which finds their
     models and proposes one. Every other setting has a working default or belongs to a feature they
     turn on later. Save the answers.
  3. Show the block below and offer `smithy setup block add <file>`; add it only on a yes.
  4. If smithy is not on PATH, offer once `smithy setup path add` (one line in the user's shell
     startup file) so `smithy status` works in a terminal.
- **On first use**: a skill that needs an unset setting asks just that one (models: every
  missing roster role in one message), once, and saves it: `--repo` for answers about this repo (where
  specs go), user-level otherwise (models, merge and cleanup defaults).

## Routines and bots

Both need the daemon (bare `smithy` starts it). Set one up only when the user asked for it.

- **Routine**: the tool `routine` in a bot's session; elsewhere `smithy cron add <name> --prompt
  "<what to do, complete in itself>" --when "weekdays at 9:00" --tz <zone>`, or `--github
  pr_opened|pr_red|issue_labeled|dependabot_alert` (`--label` with `issue_labeled`), `--watch <path>`, `--webhook` instead of
  `--when`. It is on at once: say when it runs, and that `smithy cron disable <name>` stops it.
- **Bot**: somebody to talk to in the web app or a chat channel, with instructions of its own. The
  tool `bot` (`propose`) in a bot's session; elsewhere write `~/.smithy/bots/<name>.md`:

  ```markdown
  ---
  about: <what it is for, one line>
  skills: <installed skills, comma separated; optional>
  autonomy: <auto merges what it builds, manual asks; unset: the user's mode>
  ---
  <what it does, how, and what it leaves alone>
  ```

  Set `autonomy: auto` only when the user chose it. Answering in a chat channel takes an entry in
  `connect.channels`, which is the user's to add in Settings.

## Agent instructions block

`smithy setup block add` copies this block, markers included:

<!-- use-smithy:start -->
## Agent skills

This machine has the smithy skills installed (use-smithy, smelt, warden, ledger, scout, tend,
hush, simple). Before any software work, load the `use-smithy` skill and follow it: it says
which installed skill fits (build with smelt, parallel tasks with warden, decisions and docs
with ledger, facts with scout, open PRs with tend) and the rules they share.
<!-- use-smithy:end -->
