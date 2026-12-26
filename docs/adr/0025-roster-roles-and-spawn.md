# 0025 · One roster, roles, spawn and a three-rung harness ladder

- Status: accepted; supersedes the tier part of [0006](0006-judge-tier-and-decision-models.md) and the role chains of [0019](0019-model-roles-with-fallback-chains.md)
- Date: 2026-12-09

## Context and Problem Statement

smithy grew as a router for one harness. A tier resolves against the orchestrator's own harness, so a
Claude session asking for 20 cheap builders gets 20 Claude cheap, never DeepSeek through opencode.
`roles.*` (0019) exists but warden never reads it, and the word "role" there means a model selector
(`main`, `cheap`, `strong`, `decisions`, `btw`). A child agent returns free text through in-memory
mail, its tree is lost on restart, API-backed agents cannot delegate, nothing caps depth, and the UI
shows one level of children. The research and every round of decisions are in the v0.31 spec.

## Decision Outcome

**Roster.** One `roster` key in `config.json`:
`{limits: {max_depth, max_running}, models: [{id, tier, roles[], fallback[]}], roles: {<name>: {spawn[], tools?, about?}}}`.
A model id is `<harness>:<provider>/<model>[#effort]`. Settings stay JSON, documents Markdown,
history SQLite; no TOML.

- **Tiers stay** as the one ordinal axis (`cheap < mid < strong`): retry escalation, agent floors
  (adversary and security at least `mid`), the batch floor and speed caps need an order. This keeps
  the tier part of 0006 except `judge`, which stops being a tier and becomes the `decide` role.
- **Tier `top`** sits above strong for decisions only: `decide` and `smithy consult` resolve at top, else strong (logged); no other role resolves to a top model; old `judge` and `roles.decisions` migrate to top.
- **Roles are the second axis**: what a model may or is good at. Built in: orchestrate, plan, build,
  test, review, explore, docs, decide, watch. Users add, edit and remove their own; built-ins can be
  edited, not removed. The 0019 selectors (`main`, `cheap`, `strong`, `decisions`, `btw`) are no longer
  called roles; the `fallback` list per model replaces their chains, with the same trigger (usage
  limit, quota or auth failure) and the same record of each try in the task's `attempts`.
- **Resolution**: a task gets a role and a minimum tier from `smithy route`; the pick is the first
  roster entry with the role and a tier at or above the minimum, cheapest tier first, then roster
  order. The resolved model and the reason are logged on every launch. With no entry for the role the
  run asks the user once, or, with nobody to ask (an autonomous or launched worker), uses the session
  model and logs it; it never inherits silently.
- **Migration**: on first load, `models.<harness>.<tier>` and `roles.*` become an equivalent roster
  once (conflicts keep the tier from `models.*` and the roles from `roles.*`). The old keys keep
  working until the roster exists, then are reported as deprecated. Removed in 0.33 with the keys
  `models.*`, `roles.cheap`, `roles.strong` and `roles.decisions` (TK-247): update through 0.32 or set models again.

**Spawn lifecycle.** `smithy spawn --role <r> | --model <id> <prompt-file>` prints a task id;
`smithy await`, `get`, `cancel` and `answer` complete the set. The CLI is the contract; MCP tools are
generated from the same command table, so no capability is MCP-only.

- A task is written to its own SQLite table before `spawn` returns. States: submitted, working,
  input_required, completed, failed, cancelled, rejected. Terminal states never change; tasks survive a
  daemon restart and `await` resumes. `await` defaults to 600 s, exits 0 on a terminal state and 124 on
  timeout.
- A role may spawn only the roles in its `spawn` list. Depth beyond `limits.max_depth` (default 3) or a
  disallowed role is `rejected` with the reason; cancelling a task cancels its subtree. Spawns over
  `session.max` stay `submitted`, first in first out.
- A child is asked to finish with the standard result (`done:` state, at most 5 lines of summary,
  artifacts, verdict) in `$SMITHY_RESULT_FILE`. It is asked, never enforced: when it is missing or
  malformed the wrapper builds it from the exit code, git state and last message, with no retry.
- Classic mode: children have no ask-the-user tool. A question reaches the parent as `input_required`;
  the orchestrator answers, else `decide`, else the user.
- Agents never see token, context or cost meters (logs only); they get a time and time zone tool.

**Harness ladder.** Every harness joins at the first rung it supports: ACP, headless with JSON, or a
PTY with status hooks (working, waiting for permission, done) posted to the daemon with a token
scoped to the task and invalid once it is terminal. The catalog records the rung and only the fields
that differ. Qwen Code and FreeHand join through ACP; Codebuff comes through the PTY rung; Gemini is
dropped.

**Roadmap, not built: USD budgets.** Per-model prices, a per-task or per-day budget in dollars and a
cost cap on spawn are not part of this decision. Depth, `max_running`, `session.max` and the daily
launch cap are the only limits for now. Revisit once reported cost exists for more than one harness.

**Not decided here.** Bot mode (peers instead of parent and child, direct questions from workers to the
user, channels). Only its schema is designed, in [bot channels](../design/bot-channels.md).

## Consequences

- Good: a Claude orchestrator can send builders to DeepSeek and reviews to Codex; one concept (role)
  replaces two meanings; every agent that its role allows can delegate and the tree persists.
- Good: tier behaviour is unchanged, so the tested routing floors and escalation keep their meaning.
- Bad: a migration to get right and two ways to pick a model until the old keys are gone (they are, since 0.33).
- Bad: a user must tag models once; onboarding proposes a roster to keep that short.
- Neutral: `docs/roster.md` and `docs/settings.md` describe the new keys; 0019's custom provider
  section still applies.
