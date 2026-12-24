### New

- Background runs have a list of their own on Sessions, with their real state and the first line of what they were asked as their name. They no longer fill the code list and Recent.
- The line under a working chat says what the agent does, such as "Reading README.md", and tools from any MCP server have a readable name.
- The full screen shows a question in a large card with its answers always in view, also on a phone.
- Recent shows one row for each bot, with the last thing said.
- The chat shows the model Claude Code reports when you did not pick one, and Context lists its parts even when the size of the window is not known.

### Fixed

- Sessions showed the same count of changed lines for every session of a folder. The count now shows only when the folder belongs to one session.
- The time a session worked counted the hours between your messages.
- An agent that could not start showed the help of the command line as its reason.
- A question answered in a chat app showed a number and not the app.

### Details

- `GET /v1/sessions` takes `background=1` for only the background runs, or `background=0` to leave them out.
