### Highlights

- **Talk with smithy in a chat, and it builds.** Every message in a chat channel opens a thread, and the thread is one conversation that keeps what was said. Ask for something and smithy builds it on a branch, shows it and merges it, or asks you first.

### New

- Auto and manual mode, from the chat: say "work in auto mode" and confirm it with the button. In auto mode (`auto.merge main`) the bot merges its own pull requests once their checks pass.
- Ask a bot to write something down for later and it creates an issue in Linear, or on smithy's board, with the new tool `issue`. It waits for a person.
- Routines: ask a bot for something regular ("every weekday at nine, tell me what merged") and turn it on with a button. Each run answers in a thread of its own, or posts nothing when there is nothing to tell. `smithy cron add` takes `--channel`, `--as` and `--tz`.
- Talk to a bot in the web and desktop app, with no chat app: pick it in the row at the top, or in "To" on the home screen, and write. That row shows as many bots as fit, the ones that need you or work first, and the Bots page has them all with a search.
- Beside the conversation: the bot's routines, its other conversations, where it answers and its instructions. `/bots` shows them in the TUI. Each bot has a face, from its name or from `face` in its file.
- A new home screen: one box that writes to a coding session or to a bot, what waits on you, with its buttons, and what was worked on last.
- The bot `ideas` comes with smithy: name it in a channel's `as` and it turns loose ideas into issues.
- A chat session tells when its context passes 50% and 80%, when it was compacted, when a usage limit stops it and why a turn failed. Discord and Telegram show that smithy is writing.

### Fixed

- An issue moves to Done when its pull request is merged, not when it is ready. Until then it waits in the team's review status, or stays in progress when there is none.
- In Docker, smithy no longer takes a running process for a dead one when the clock of the machine is corrected.
- Try again, pressed while the blocked run is still ending, starts the task when it has ended.
- The lists of the web app (Decisions, Sessions, Projects, Plans, Automations, Memory) stand in one column in the middle instead of spreading to the edges.
- Decisions and Sessions show what there is in other projects when the current one has nothing, instead of an empty page.
- A question of a chat session (merge this?, which one?) is asked in its own thread. It went to the alerts channel when the bot had one.

### Details

- `POST /v1/sessions` takes `bot`, the name of a bot, instead of an agent and a model.
- Removed: `idea:` in the main Telegram chat, with its plan and its yes or no, and `POST /v1/chat/intake`. Write to a bot in a chat channel instead.
- `smithy auto report` takes a new state, `ready`; `completed --pr` from an agent counts as `ready`, and the loop reports the merge.
- A bot in auto mode whose GitHub token may not read the checks of a pull request asks before it merges. GitHub answers "no checks" to such a token. Give it read access to Actions and Commit statuses.
- A schedule has a time zone, `tz`. A routine is turned off after three failed runs in a row and runs at most every 15 minutes.
- `auto.merge` takes a third value, `main`. In batches it is `auto`: their pull requests to the default branch stay yours.
