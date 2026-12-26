### Highlights

- The TUI has your bots next to your sessions: `tab` goes from one to the other. Each bot shows whether it needs you, what it said last and how much of it is new, and `enter` talks with it.

### New

- Name several bots with `@` in one conversation and the bot you talk with asks each of them. Every side reads by name in the TUI, without the words smithy adds for the agents.
- A program that an agent runs with `run_code` and that stops now says in which line, what it had already done, and how the call that failed goes.
- A search in your apps gives the best action with everything and the others in one line each, about a third of the text for Gmail. A call with wrong arguments says so before you are asked to allow it.

### Fixed

- A short result of a workflow's `code` step, such as `[1,2]` or `false`, could come back damaged.
- A routine's run that had ended showed as running in the TUI.

### Details

- A bot that another one asked merges by itself only when every bot in the line is in auto mode. A session that a bot started never does: it sends the pull request to that bot.
- The file of a bot you delete is kept in `~/.smithy/bots/archived/`.
