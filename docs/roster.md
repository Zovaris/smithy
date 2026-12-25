# Roster, roles and custom providers

smithy picks a model by **role** and **tier** from one list, the roster. It lives in the `roster`
key of your own `config.json` (never a repo's) and works on any harness: a Claude session can send
builders to DeepSeek through opencode and reviews to Codex.

```
smithy onboard                                   # detect harnesses and models, propose a roster, save on your yes
smithy roster                                    # models, roles and limits
smithy roster model add opencode:deepseek/deepseek-chat --tier cheap --roles build,explore
smithy roster model set codex:openai/gpt-5 --tier strong --roles review,decide --fallback opencode:deepseek/deepseek-chat
smithy roster resolve build --min mid            # the model a build run gets, and why
smithy roster limits max_depth=4 max_running=30
```

On the web the same list is Settings → Models; in a chat, `smithy guide settings` and
`smithy guide delegate` print what an agent needs to read and use it.

## Models and tiers

A model id is `<harness>:<provider>/<model>[#effort]` (`claude:anthropic/claude-opus-5`,
`opencode:deepseek/deepseek-chat#low`). Each model has one tier and the roles it may do.

| Tier | For |
|---|---|
| `cheap` | small, mechanical or read-only work |
| `mid` | most features |
| `strong` | risky, hard or large work and the last fix round |
| `top` | decisions only: `decide` and `smithy consult` resolve at top, else strong; no other role picks a top model |

Tiers are ordered (`cheap < mid < strong < top`): retry escalation, agent floors and the batch
floor need an order. smithy ships no model names; `smithy onboard` proposes a roster for the
harnesses it finds and, run again, shows a diff and keeps entries you edited.

## Roles

A role says what a model may do. Built in: `orchestrate`, `plan`, `build`, `test`, `review`,
`explore`, `docs`, `decide`, `watch`. Add your own (`smithy roster role add fixer --spawn explore
--about "fixes small bugs"`); built-ins can be edited, not removed. A role's `spawn` list names the
roles it may start.

Work resolves to the first roster model that has the role at the minimum tier or above, cheapest
tier first, then roster order; `smithy route` picks the role and minimum tier per task and the pick
and its reason are logged on every launch. With no model for a role, a run asks you once, or, with
nobody to ask (an autonomous or launched worker), uses the session's model and logs it. After 3
successful runs of a model for a role outside the roster, smithy suggests adding it once
(`smithy roster suggest`).

## Limits

| Limit | Default | Range | Means |
|---|---|---|---|
| `max_depth` | 3 | 1-5 | levels of spawned children below a session; a deeper spawn is `rejected` with the reason |
| `max_running` | 20 | 0 or more | spawned agents running at once; the rest wait as `submitted`, first in first out |

Change them with `smithy roster limits max_depth=N` (a value outside 1-5 is refused with the
range), in Settings → Models, or by saving the roster whole (`PUT /v1/roster`). `session.max`
(20-100, default 20) caps sessions working at once and `auto.max_per_day` (0 for no limit, else
50-200, default 50) the issues autonomous mode launches a day. Agents cannot change any of these:
`roster`, `session.max` and `auto.max_per_day` are owner-only, so `config_set` refuses them.

## Spawn, await, get, cancel

An agent starts a child with `smithy spawn --role <r> | --model <id> <prompt-file>`, which prints a
task id at once. `smithy await <id>` waits for its end or its question (exit 0 on a terminal
state, 124 on timeout, default 600 s), `smithy get <id>` reads it without waiting, `smithy answer
<id> "<text>"` answers a child in `input_required` and `smithy cancel <id>` cancels it and its
whole subtree. The same verbs are MCP tools; nothing is MCP-only. The text agents read is
`smithy guide delegate`.

- Tasks are rows in SQLite (submitted, working, input_required, completed, failed, cancelled,
  rejected) and run as detached processes, so a daemon restart keeps them and `await` resumes.
  Terminal states never change.
- A child is asked to end with a `done:` result in `$SMITHY_RESULT_FILE`; a missing or malformed one is
  built from the exit code, git state and last message, with no retry.
- A child has no ask-the-user tool: its question reaches the parent as `input_required`; the parent
  answers, else the `decide` role (`smithy consult`), else you.
- A spawned task carries a token its runner issues; it reaches only its own subtree.
- The TUI agents panel and the web draw the whole tree, children under parents at any depth, live.

## Fallback

A model's `fallback` list names other roster models. When a run fails with a usage limit, a quota
or an auth error, smithy runs the same turn on the next one and records each try in the task's
attempts:

- in the chat: `claude usage limit → using codex:gpt-5`, also a toast on the web and the status
  line in the TUI;
- on stderr for `smithy agent --role` and `smithy consult`;
- as `roster_resolve` and `attempt` events in smithy's log.

When every entry fails, the run stops with an error naming each. Try it without spending a limit:
`SMITHY_FAKE_LIMIT=claude smithy daemon` makes every `claude…` entry count as limited.

## Settings from before the roster

Up to 0.31 models lived in `models.<harness>.<tier>`, `roles.cheap`, `roles.strong` and
`roles.decisions`. 0.32 turned them into a roster the first time it ran; from 0.33 on nothing reads
them. If you skipped 0.32, run it once first (`smithy roster` is enough) or set your models again
with `smithy onboard`. Until then smithy says there is no roster: `smithy route` prints `-`,
`smithy agent --role <role>` stops, and a run with only a tier, or `smithy consult`, uses the CLI's
default model and says so. `smithy config unset models` (and `roles.cheap`…) removes the leftovers.

`roles.main` (new sessions) and `roles.btw` (`/btw`) are not models of the roster and stay as they
are; without a roster `smithy agent --role main|btw` runs them.

## Custom providers

A service you pay for that is not a built-in API agent, as long as it speaks the OpenAI Chat
Completions API or the Anthropic Messages API, becomes an API agent of its own:

```
smithy config set provider.kodo.url https://api.example.com/v1
smithy config set provider.kodo.protocol openai        # or anthropic
smithy auth set provider-kodo                           # reads the key without echo
smithy config set provider.kodo.models "kodo-large"    # optional: when /models lists none
smithy roster model add api:kodo/kodo-large --tier mid --roles build
```

It shows up as `api:kodo` with the built-in API agents (Settings → Agents on the web, the agent
picker in the TUI) and runs as `api:kodo/<model>` anywhere an API agent does: a session, a roster model, `smithy agent --backend api --model kodo/<model>`, `auto.agent`. Its models come from the
endpoint's `/models` when it answers, else from `provider.kodo.models`. For `openai` the URL is
the API's base, `/v1` included (smithy calls `<url>/chat/completions`); for `anthropic` it is the
host (`<url>/v1/messages`). On the web, Settings → Models → Your own providers adds, edits and
removes one, and Test connection lists its models without spending a token. In a roster fallback list a
401 or 403 (auth), 402 (quota), a 429 that outlasts the retries or no stored key moves to the next
entry, on every path that runs a turn: web and TUI chat sessions, `/btw`, `smithy agent --role`
(with `--bg` too) and the workers that use it. The session then shows the entry that answered.

A Claude-compatible gateway for the claude CLI (a proxy that speaks the Anthropic Messages API)
is the same setting with no protocol:

```
smithy config set provider.mygw.url https://gateway.example.com
smithy auth set provider-mygw          # reads the key without echo
smithy roster model add claude:mygw/sonnet --tier mid --roles build
```

An `anthropic` provider can be both: set `provider.<name>.harness claude` and `<name>:<model>`
runs the claude CLI through it too.

The key stays in smithy's encrypted auth store; the config refuses any `provider.<name>.*`
setting besides `url`, `protocol`, `models` and `harness`, and plain `http` is accepted only for
this machine (127.0.0.1, localhost). Every `provider.<name>.*` setting, for API providers and claude CLI gateways alike, is read only
from your own settings file, never a repo's, so a checkout cannot point a stored key somewhere
else; one in a repo's `.smithy/config.json` is ignored with a warning, and `--repo` refuses it. The key reaches a CLI only
in its environment, never as an argument or in a log.

What each harness accepts:

| Harness  | Custom endpoint                                                                     | smithy wires it |
| -------- | ----------------------------------------------------------------------------------- | --------------- |
| claude   | `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` (Claude Code's LLM gateway settings)  | yes             |
| codex    | `model_providers.<id>` in `~/.codex/config.toml` (`base_url`, `env_key`), OpenAI API | no              |
| opencode | a provider's `options.baseURL` in `opencode.json`                                   | no              |
| pi       | a custom provider in `~/.pi/agent/models.json`                                      | no              |
| gemini   | `GOOGLE_GEMINI_BASE_URL`, Gemini API only                                           | no              |
| cursor   | none                                                                                | no              |

For claude smithy sets `ANTHROPIC_BASE_URL` and `ANTHROPIC_AUTH_TOKEN` and blanks
`ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` so your own login never reaches the gateway.
For the others, set the provider up in that CLI's own config and add the model to the roster under that CLI
(`opencode:mygw/model`).

See [ADR 0025](adr/0025-roster-roles-and-spawn.md) for the roster design.
