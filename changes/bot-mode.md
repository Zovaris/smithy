### Highlights

- **Talk with smithy in a chat, and it builds.** Every message in a chat channel opens a thread, and the thread is one conversation that keeps what was said. Ask for something and smithy builds it on a branch, shows it and merges it, or asks you first.

### New

- Auto and manual mode, from the chat: say "work in auto mode" and confirm it with the button. In auto mode (`auto.merge main`) the bot merges its own pull requests once their checks pass.
- Ask a bot to write something down for later and it creates an issue in Linear, or on smithy's board, with the new tool `issue`. It waits for a person.
- A chat session tells when its context passes 50% and 80%, when it was compacted, when a usage limit stops it and why a turn failed. Discord and Telegram show that smithy is writing.

### Fixed

- An issue moves to Done when its pull request is merged, not when it is ready. Until then it waits in the team's review status, or stays in progress when there is none.
- In Docker, smithy no longer takes a running process for a dead one when the clock of the machine is corrected.
- Try again, pressed while the blocked run is still ending, starts the task when it has ended.
- A question of a chat session (merge this?, which one?) is asked in its own thread. It went to the alerts channel when the bot had one.

### Details

- Removed: `idea:` in the main Telegram chat, with its plan and its yes or no, and `POST /v1/chat/intake`. Write to a bot in a chat channel instead.
- `smithy auto report` takes a new state, `ready`; `completed --pr` from an agent counts as `ready`, and the loop reports the merge.
- `auto.merge` takes a third value, `main`. In batches it is `auto`: their pull requests to the default branch stay yours.
