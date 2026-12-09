# Model roles, fallbacks and custom providers

> From v0.31 the roster in `config.json` replaces these chains: each model has a tier, roles and a
> `fallback` list, and work is resolved by role and minimum tier on any harness (ADR 0025). The
> `roles.*` chains below keep working until a roster exists. The custom provider part still applies.

smithy picks a model by **role**. Each role is a chain: the first entry is the primary, the rest are
fallbacks smithy moves to when an entry hits a usage limit, a quota or an auth error.

| Role        | Setting           | Used by                                     | When unset                                  |
| ----------- | ----------------- | ------------------------------------------- | ------------------------------------------- |
| `main`      | `roles.main`      | new sessions (TUI, web, chat apps)          | `session.agent` + `session.model`           |
| `cheap`     | `roles.cheap`     | `smithy agent --role cheap`                 | `models.<harness>.cheap`                    |
| `strong`    | `roles.strong`    | `smithy agent --role strong`                | `models.<harness>.strong`                   |
| `decisions` | `roles.decisions` | `smithy consult`                            | `$CONSULT_MODEL`, judge tier, strong tier   |
| `btw`       | `roles.btw`       | `/btw` side questions, `/handoff` files     | `btw.model`, else `session`                 |

## Entries

```
smithy config set roles.main "claude:opus,codex:gpt-5,mygw:sonnet"
smithy config set roles.btw  "session,claude:haiku"
```

- `<agent>:<model>`: an agent CLI (claude, codex, opencode, gemini, cursor, pi, …) and a model.
- `<agent>`: the agent's own default model.
- `api:<provider>/<model>`, `acp:<cli>`: as for `session.agent`.
- `session`: the session's own agent and model (for `btw`).
- `<provider>:<model>`: a custom provider (below).

Edit them in the TUI (`/config`, the "model chain" rows: type an entry and enter to add,
shift+↑↓ to reorder, ctrl+t to make it the primary, delete to remove, enter to save) or on the web
(Settings → Roster once a roster exists; see `smithy roster`).

## Fallback

When an entry fails with a usage limit, a quota or an auth error, smithy runs the same turn on the
next entry and says so:

- in the chat: `claude usage limit → using codex:gpt-5 (role main)`, also a toast on the web and
  the status line in the TUI; the session stays on the new agent;
- on stderr for `smithy agent --role` and `smithy consult`;
- as a `role_fallback` event in smithy's log.

When every entry fails, the run stops with an error naming each:
`role main: every entry failed: claude:opus (usage limit), codex:gpt-5 (auth)`.

Try a chain without spending a limit: `SMITHY_FAKE_LIMIT=claude smithy daemon` makes every
`claude…` entry count as limited before it runs.

## Custom providers

A service you pay for that is not a built-in API agent, as long as it speaks the OpenAI Chat
Completions API or the Anthropic Messages API, becomes an API agent of its own:

```
smithy config set provider.kodo.url https://api.example.com/v1
smithy config set provider.kodo.protocol openai        # or anthropic
smithy auth set provider-kodo                           # reads the key without echo
smithy config set provider.kodo.models "kodo-large"    # optional: when /models lists none
smithy config set roles.main "api:kodo/kodo-large,claude:opus"
```

It shows up as `api:kodo` with the built-in API agents (Settings → Agents on the web, the agent
picker in the TUI) and runs as `api:kodo/<model>` anywhere an API agent does: a session, a role
chain, `smithy agent --backend api --model kodo/<model>`, `auto.agent`. Its models come from the
endpoint's `/models` when it answers, else from `provider.kodo.models`. For `openai` the URL is
the API's base, `/v1` included (smithy calls `<url>/chat/completions`); for `anthropic` it is the
host (`<url>/v1/messages`). On the web, Settings → Agents → Custom providers adds, edits and
removes one, and Test connection lists its models without spending a token. In a role chain a
401 or 403 (auth), 402 (quota), a 429 that outlasts the retries or no stored key moves to the next
entry, on every path that runs a turn: web and TUI chat sessions, `/btw`, `smithy agent --role`
(with `--bg` too) and the workers that use it. The session then shows the entry that answered.

A Claude-compatible gateway for the claude CLI (a proxy that speaks the Anthropic Messages API)
is the same setting with no protocol:

```
smithy config set provider.mygw.url https://gateway.example.com
smithy auth set provider-mygw          # reads the key without echo
smithy config set roles.main "mygw:sonnet,claude:opus"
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
For the others, set the provider up in that CLI's own config and name the CLI in the chain
(`opencode:mygw/model`).

See ADR 0019 for the design and [ADR 0025](adr/0025-roster-roles-and-spawn.md) for what replaces the chains.
