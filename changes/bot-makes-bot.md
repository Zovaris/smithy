### New

- Ask a bot in a chat for a new bot, or let it propose one. A button shows what it is for, where it answers and whether it merges by itself, and only your press creates it.
- The new bot can take a channel you have or get a new one, on Discord, Slack or Telegram. Without the permission for that, the bot is created anyway and the chat says which one is missing.
- One topic of a Telegram group can be a channel with a bot of its own.

### Details

- MCP tool `bot` (`list`, `propose`) in the session of a chat thread, over `POST /v1/bus/bot`. The proposal is kept in the question (`makes`), so it outlives a daemon restart. A routine's session cannot propose until a person writes in it.
- Permissions for a new channel: Discord Manage Channels, Slack bot scope `channels:manage`, Telegram Manage Topics ([docs](docs/settings.md#bots)).
- A Telegram topic is `"channel": "<group>/<topic>"` in `connect.channels`. All of it is one conversation, since topics have no threads.
