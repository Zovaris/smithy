### Highlights

- Usage scripts: drop a script in `~/.smithy/usage/` and smithy shows that provider's 5-hour,
  weekly and monthly usage in the status bar and on the Usage page, like Claude's and Codex's.
  CodexBar custom provider scripts work as they are.

### New

- A usage script gets its provider's key from Settings > API keys (`SMITHY_API_KEY`, with
  `SMITHY_PROVIDER` and `SMITHY_BASE_URL`), so it holds no key of its own; it gets that one key
  and no other.
- The Usage page has a Plan limits section: every agent's windows, with who reported them.

### Details

- `internal/usagescript`: `List` (a file's name and extension pick its interpreter, an argv, never
  a shell line), `Run` (timeout, 256 KB of output, stderr to the daemon log, the bound key struck
  out of the log, the report and the error as `[key]`) and `Parse` (windows with `used` as a share
  or `used`/`limit`, `resets_at` as Unix seconds or RFC 3339, `spend.today`; a report that is not
  numbers is refused whole). `codexbar.mjs` is the embedded adapter for `<name>.codexbar.js`.
- `GET /v1/usage/limits` adds `source: "script"`, `script`, `error`, `spend_today` and a window's
  `label`. A script first runs when a client asks, then again behind the held answer once it is
  older than `usage.interval` (default 5 minutes); `usage.timeout` (default 20 s) stops a run.
- Settings `usage.interval`, `usage.timeout`, `usage.<name>.provider`, `usage.<name>.agent` are
  read from the user's own file only (`config.UserOnly`) and are owner-only over the API.
- Docs: `docs/usage-scripts.md`.
