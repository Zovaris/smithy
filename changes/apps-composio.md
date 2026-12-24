### Highlights

- Bots can use your mail, calendar, documents and about a thousand other apps through Composio. You choose which bots use each one, and smithy asks you before an action changes something.

### Details

- `smithy mcp --apps` gives a session `apps_search` and `apps_run`. The daemon holds the key, checks each call and talks to Composio, so no agent sees the key (ADR 0027, [docs](docs/apps.md#apps)). Nobody may use an app by default; the choices are in `~/.smithy/apps.json`.
