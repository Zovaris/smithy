# Usage scripts

smithy shows an agent's plan limits (5-hour, weekly, monthly) only when it has a real number:
Claude reports its windows in each turn, Codex answers through its CLI. For any other provider
you can give smithy the number yourself with a **usage script**: a small program that asks the
provider and prints one JSON report. smithy shows it in the status bar and on the Usage page like
its built-in sources.

## Add one

Put a file in `~/.smithy/usage/`. Its name up to the first dot is the script's name; the rest
picks how it runs:

| File | Runs with |
| --- | --- |
| `<name>.sh`, `.bash`, `.zsh` | that shell |
| `<name>.py` | `python3` (else `python`) |
| `<name>.js`, `.mjs` | `node` (else `bun`) |
| `<name>.ts` | `bun` (else `deno`) |
| `<name>.rb`, `.ps1` | `ruby`, `pwsh` |
| `<name>` (executable, no extension) | itself |
| `<name>.codexbar.js` | a CodexBar custom provider script, through smithy's adapter (below) |

The name is lower-case letters, digits, `_` or `-`. Other files in the folder are ignored.

## What a script prints

One JSON object on stdout:

```json
{
  "windows": [
    { "id": "five_hour", "used": 0.31, "resets_at": 1796680460 },
    { "minutes": 10080, "used": 12, "limit": 48, "resets_at": "2026-12-11T21:53:01Z" },
    { "id": "month", "label": "Monthly credits", "used": 3.5, "limit": 20 }
  ],
  "spend": { "today": 1.25 }
}
```

- `windows`: at most 8. Each needs `used` and an `id` or `minutes`.
  - `id`: `five_hour`, `seven_day`, `month`, or your own (lower-case letters, digits, `_`, `-`).
    Without it the id comes from `minutes` (300 is `five_hour`, 10080 is `seven_day`, 28 to 31
    days is `month`).
  - `used`: the share used, 0 to 1. With `limit` the two are amounts and smithy shows
    `used / limit` (over the limit shows as full).
  - `resets_at`: Unix seconds or an RFC 3339 time. A window past its reset is not shown.
  - `label`: your name for the window (40 characters at most), shown on hover and for a window
    that is not the 5-hour, weekly or monthly one.
- `spend.today`: what the provider says you spent today, in USD. Optional.

A report smithy cannot read as numbers (no `used`, a share over 1 with no `limit`, a bad time) is
refused whole and the reason shows on hover: smithy never fills in a number.

Exit 0 with the report. On failure print the reason to stderr and exit non-zero: the last stderr
line is what smithy shows, and every stderr line goes to the daemon log (`~/.smithy/daemon.log`)
as `usage script <name>: …`.

## The provider's key

A script does not need to hold a key. smithy binds each script to **one** provider of
Settings > API keys and passes that provider's stored key in the script's environment:

| Variable | Value |
| --- | --- |
| `SMITHY_PROVIDER` | the provider's name |
| `SMITHY_BASE_URL` | its base URL (`provider.<name>.url`) |
| `SMITHY_API_KEY` | its stored key (absent when none is stored) |

- The binding is the provider with the script's own name, or `usage.<name>.provider`.
- A script gets its provider's key and no other: there is no way to ask for another provider's.
  A script bound to no provider gets none of the three variables.
- The key is only in the environment: never an argument, never in the log. If a script prints it
  (stderr, its report, an error), smithy replaces it with `[key]` before anything is logged, shown
  or sent to a client.
- `usage.*` settings are read from your own settings file only; a repository cannot set them.

```sh
#!/bin/sh
# ~/.smithy/usage/acme.sh: bound to the provider "acme"
curl -fsS -H "Authorization: Bearer $SMITHY_API_KEY" "$SMITHY_BASE_URL/usage" |
  jq '{windows: [{id: "five_hour", used: .five_hour.used, limit: .five_hour.limit, resets_at: .five_hour.resets_at}]}'
```

## Which agent it shows as

A script bound to a provider reports for that provider's API agent (`api:<provider>`), so the
status bar shows it while a session on that agent is in front. `usage.<name>.agent` names another
agent (for example `opencode`, when OpenCode is what you run on that provider). A script bound to
no provider shows under its own name.

## When it runs

The daemon runs a script the first time a client asks for usage, then again when its answer is
older than `usage.interval` minutes (default 5) and a client is still showing usage; nothing runs
while no one looks. A run is stopped after `usage.timeout` seconds (default 20). It runs as you,
with an argument list (never a shell line), in `~/.smithy/usage/`, with at most 256 KB of output.

| Setting | Default | Meaning |
| --- | --- | --- |
| `usage.interval` | `5` | Minutes between two runs of a script, 1 to 1440. |
| `usage.timeout` | `20` | Seconds a script may run, 1 to 120. |
| `usage.<name>.provider` | the script's name | The provider whose key the script gets. |
| `usage.<name>.agent` | `api:<provider>` | The agent the report shows as. |

## CodexBar provider scripts

A CodexBar custom provider script (a file that calls
`defineProvider({ id, fetchUsage })`) works as it is: copy or link it as
`~/.smithy/usage/<name>.codexbar.js`. smithy runs it with `node` (or `bun`) through a small
adapter that gives it CodexBar's `ctx` (`http.get`, `http.post`, `date`, `env.timeZone`, `fail`)
and turns the snapshot's `primary`, `secondary` and `tertiary` windows (`usedPercent`,
`windowMinutes`, `resetsAt`, `title`) into the report above. The snapshot's other parts (detail
rows, extra windows, identity) are CodexBar's and are left.

When the script is bound to a provider with a stored key, the adapter puts that key in the
`Authorization: Bearer …` header of the script's requests, in place of the one written in the
file, so the copy in `~/.smithy/usage/` can hold a placeholder instead of the key.
