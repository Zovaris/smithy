### New

- When an idea is built, smithy runs it and shows you in the thread what it does: screenshots, real requests, a command's output, whatever fits the project. Press Merge, or say what to change and it builds that and shows it again.
- Auto and manual mode for ideas. In auto mode (`auto.merge main`) smithy merges a pull request of an idea into the default branch by itself, once it was shown and its checks pass. Say "work in auto mode" in the chat and confirm it.

### Details

- `auto.merge` takes a third value, `main`. `manual` and `auto` still leave the default branch to you.
- On Slack the files need the `files:write` scope; without it the message goes without them.
- In Docker, smithy no longer takes a running process for a dead one when the clock of the machine is corrected.
- A pull request that the orchestrator did not report is taken from its card, and one that comes from a fork is never shown or merged.
- Try again, pressed while the blocked run is still ending, starts the task when it has ended.
