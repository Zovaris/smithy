### Highlights

- A bot is now a file. Write `~/.smithy/bots/<name>.md` with its instructions and, if you want, its model or role, skills and autonomy, and name it in a channel's `as`. The bot `smithy` comes built in, and a file of yours replaces it.
- In a chat, smithy merges what it built by itself in auto mode, or asks with a button in manual. Either way it checks the pull request first and never merges one with a failed or unfinished check.

### Fixed

- The rule that smithy does not merge pull requests from forks had no effect: GitHub was never asked whether one was. It is now.
- What a bot says before and after using a tool no longer runs together in the chat.

### Details

- New MCP tool `merge` for chat sessions; `mcp.tools.merge false` turns it off. `gh pr merge` in those sessions points to it.
- A pull request that got new commits after you were asked is not merged.
- A project without checks can be merged, and smithy says that it had none.
