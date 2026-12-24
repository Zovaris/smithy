### New

- The Tools page lists every tool your agents get, from smithy and from your MCP servers, with its calls and failures over 7 and 30 days, and a switch for each.

### Fixed

- `mcp.tools.<name>` set to `false` also holds for agents that run on an API key.

### Details

- `GET /v1/tools` counts the tool calls already in the event log. Codex and ACP sessions write none, and the page says so.
