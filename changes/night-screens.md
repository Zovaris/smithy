### Highlights

- Any bot can do something by itself, also without a chat app: it answers in smithy.

### New

- A bot's page offers **Give it something to do by itself**, which opens the automation form for that bot.
- A workflow can be deleted from Automations. Its past runs stay, and one that a routine runs is kept until that routine goes.
- Sessions show how many are working and how many need you on their tabs.
- Usage says what was spent in the last 7 and 30 days beside today.

### Fixed

- A task that only waits for another one is no longer shown in red as "blocked".
- A new automation starts in the project you are in. With no default project set, it was made without a folder and failed when it ran.
- Routines at the same hour no longer cover each other on the line of the day: they show as one, with how many.
- The Board said there was no project when there was one, and hid **Start** until you pointed at the task.
- When a page cannot be read, it says what, why, and lets you try again.
- A project's page lists the sessions that need you first.
- Removing the Composio key asks first.
- Session kit no longer says "not installed" of an agent that is ready.
- Empty pages say in plain words what will be there and how to start.

### Details

- `DELETE /v1/workflows/<name>`: 400 when a schedule runs it, 409 while it runs.
- `#/automations?bot=<name>` opens the form for a bot. A name is turned into small letters, numbers and hyphens as you type.
- The project switch reads the same in Decisions, Automations, Stats and Usage.
