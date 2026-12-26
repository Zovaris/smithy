# Settings: read freely, change on request

`smithy guide settings` prints this text as the installed binary knows it; when the two differ,
the binary's copy wins.

## Where they live

One JSON file, `config.json`, in the smithy home (user) and optionally in the repo (`--repo`):
the repo value wins, then the user's, then the default. Documents stay Markdown and history
stays in SQLite; never write settings anywhere else.

| Need | Command |
|---|---|
| every key, its value, source and what it does | `smithy config list` (over a hundred lines: filter it, `\| grep warden`) |
| one value | `smithy config get <key>` (exit 3: unset with no default) |
| change one | `smithy config set [--repo] <key> <value>` (JSON values stay JSON) |
| back to the default | `smithy config unset [--repo] <key>` |
| models, tiers, roles, limits | `smithy roster` (its `--help` lists the subcommands) |

smithy's MCP tools `config_get` and `config_set` take the same keys and run the same checks
(launched workers can't set). `config_set` refuses secrets and every key that decides access,
spending or what agents may do (`roster`, `session.max`, `auto.merge`, `agent.permissions`,
`guard.*`…): those are the user's, through the CLI only when they asked for exactly that change.
Who a person is and how to talk to them (`you.*`, `people`) is saved with the tool `person`, only when they say it.

## Rules

- **Read freely.** Look a value up instead of guessing or asking the user for it.
- **Change only on request.** Set a value when the user asked for that change, or when a skill
  step says to save the user's answer (`ask.timeout`, a missing roster model). Never to make your own
  task pass: a cap you hit (`session.max`, `auto.max_per_day`, `agent.timeout`) is reported, not
  raised.
- **One confirmation line.** After a change, say the key, the old and the new value, and the
  scope: `set session.max 20 -> 40 (user)`. Under hush it goes in the final `done:` block.
- **Validation is the binary's.** A rejected value comes back with the reason; fix the value
  from the reason or ask the user, never edit `config.json` by hand to get around it.
- **Workers are denied.** A launched worker, spawned child or autonomous run never changes
  settings or the roster; it names the change it needs in its report or asks its parent.
- **Secrets never go in settings.** API keys live in `smithy auth` (stdin only); a setting may
  name an env var (`decide.key_env`), never hold the key.

## Keys agents meet most

| Key | Means |
|---|---|
| `roster` | models with one tier (cheap < mid < strong < top; top only for `decide`) and their roles; edit with `smithy roster` |
| `session.max` | sessions working at once (20-100); spawned agents queue on the roster's `max_running` instead |
| `agent.effort` | reasoning effort for every agent smithy starts (cap medium); harder work gets a stronger tier |
| `agent.timeout` | minutes before a headless agent is killed |
| `agent.permissions` | `bypass`: every agent runs without its CLI's permission checks (the Docker image's default) |
| `auto.merge` | `main`: bots merge what they build; `auto`: batches merge except into the default branch; `manual`: both ask |
| `ask.timeout` | minutes to wait for the user's answer before `smithy consult` decides |
| `warden.max`, `warden.mode`, `warden.merge` | batch size, batch check speed, who merges |
| `tend.watch`, `tend.daemon` | what tend watches; whether the daemon tends batch PRs |
| `auto.max_per_day` | issues launched per day (0 = no limit; new values 0 or 50-200) |
