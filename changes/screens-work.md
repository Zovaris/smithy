### New

- Start on a task of the Board opens a new session with the project chosen and the task written for you. The card moves to Now when the session is made.
- Usage shows what each hour of today cost, by agent, and a square for each day of the last 26 weeks, which was in Stats before.
- An automation picks its agent and model from a list.

### Fixed

- The limits of a subscription show their real percent. They always said 0% or 1%, and never warned.
- The Board shows the task lists of every project when none is chosen, and their cards can be moved.
- Stats shows the workers started in the last 24 hours again: the polls of the watcher had pushed them out, and the hours were wrong when the server is in another time zone.
- Stats counts what waits on you the way the inbox does, and each other number says what it counts.
- A session without a named agent counts for the agent that ran it, not for one called "default". An agent used through ACP is the same agent in Usage.
- The list to bring in a session leaves out the ones smithy started itself.
- A plan without a title is called by its first task.
- Two runs of the bench are named by what tells them apart, instead of First and Second.
- On a phone, a routine shows its whole name and when it runs next.
- Times of automations are in 24 hours, and say when they are in your time and not the schedule's.

### Details

- `GET /v1/usage` has `hours` (cost of each hour of the server's day, by agent), and each list of `GET /v1/tasks` its `project`. Neither changes what is stored.
- `PUT /v1/tasks/status` takes a task file of a known git project too, with the same path checks. A folder counts as known once a session ran in it.
- The Activity view keeps the last 50 polls, 500 other events and every launch, with ISO times.
- Smithy knows its own agent sessions by the `.session` file next to the log of each run, and compactions by their folder. A session whose files were deleted shows again.
