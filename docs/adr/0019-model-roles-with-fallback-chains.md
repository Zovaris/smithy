# 0019 · Model roles with fallback chains across providers

- Status: accepted; role chains superseded by [0025](0025-roster-roles-and-spawn.md) (the roster, with a `fallback` list per model); custom providers still apply
- Date: 2026-12-02

## Context and Problem Statement

Models were picked in five places with five shapes: `session.agent` + `session.model` for new
sessions, `models.<harness>.<tier>` for cheap, strong and judge, `$CONSULT_MODEL` or the judge
tier for `smithy consult`, and `btw.model` for `/btw`. When an account hit its usage limit the work
stopped, unless it ran on a pool account (`smithy pool`), which only rotates accounts of
one CLI. A user with a Claude-compatible gateway had no way to point a role at it. TK-131.

## Decision Outcome

One idea, the **role**: `main`, `cheap`, `strong`, `decisions`, `btw`. Each role is a chain in
`roles.<role>`, a comma list of entries, primary first:

- `<agent>:<model>` (`claude:opus`, `codex:gpt-5`, `opencode:anthropic/claude-x`), an agent alone
  (its own default model), `api:<provider>/<model>`, `acp:<cli>`, or `session` (the session's own
  agent and model; meaningful for `btw`).
- `<provider>:<model>`, where `<provider>` is a custom provider: `provider.<name>.url` holds its
  base URL and the key lives in smithy's encrypted auth store as `provider-<name>`
  (`smithy auth set provider-<name>`). The config refuses any other `provider.*` key, so the key
  is never written to a settings file, and it reaches the CLI only as an environment variable of
  the child process, never an argument or a log line.

**Fallback.** A run that fails with a usage limit (the pool's own `pool.Detect`), a quota or an
auth error moves to the next entry. Only a failed run counts and only its last lines, so a log
that quotes a limit does not. A headless write run moves on only while it has changed nothing
(the pool's rule). Each move is said once: a `session_notice` in the transcript marked
`fallback` (the TUI puts it in the status line, the web toasts it), a `session_model` event that
moves the session to the new agent, and a `role_fallback` event in smithy's log. When every entry
fails the error names them all: `role main: every entry failed: claude:opus (usage limit),
codex:gpt-5 (auth)`. `SMITHY_FAKE_LIMIT=<agent,…>` makes entries of those agents count as limited
without running, to try a chain.

**No breaking change.** With `roles.<role>` unset the older keys are read as before:
`session.agent`/`session.model` (main), `models.<harness>.cheap|strong` (cheap, strong), judge
then strong (decisions), `btw.model` then `session` (btw). `roles.main`, when set, wins over the
last used agent; a session started on a named agent follows no chain.

**Where it runs.** `smithy agent --role <role>` (workers, consult with `roles.decisions`), the
daemon's CLI sessions (`roles.main`) and `/btw` (`roles.btw`). API sessions (`api:`) keep their
single provider.

**Custom providers per harness.** Only claude takes a custom Anthropic-compatible endpoint from
the environment (`ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN`), so `provider.<name>.harness`
accepts `claude` only. codex (`model_providers` in its config.toml), opencode (a provider's
`options.baseURL` in opencode.json) and pi (`models.json`) take a custom endpoint through their
own config files, which smithy does not write; see docs/model-roles.md.

### Consequences

- Good: one concept replaces five shapes; work survives a usage limit on any CLI.
- Good: the key path is the existing auth store; nothing new holds a secret.
- Bad: a provider entry only works with claude today.
- Neutral: the settings UIs grow a chain editor (TUI `/config`, web Settings, a lazy chunk).
