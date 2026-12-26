### New

- Apps also work with a personal Composio key (`ck_`, the plan "For You"). Paste it like the key of a project: smithy sees which one it is.
- When Composio does not say whether an action only reads, the question has a third answer, "always allow". The app's settings list the actions you allowed and take them back.

### Details

- A personal key goes to Composio's MCP server and not to its REST API. The daemon calls it; agents still get `apps_search` and `apps_run` and nothing of the server's own instructions, remote shell or workbench (ADR 0027).
- With a personal key every action asks unless you said "always allow" (`always` in `~/.smithy/apps.json`), and none runs without your own connected account, so Composio's paid ones are not used.
