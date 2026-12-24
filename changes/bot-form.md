### New

- The web app creates a bot from a short form: its name, what it is for, what it does, whether it merges by itself, and where it answers. That is only the app, a channel you have, or a new one on Discord, Slack or Telegram.

### Details

- `PUT /v1/bots/{name}` takes `channel`, or `new_channel` with `app`, for a new bot. The answer says in `said` what came of it.
