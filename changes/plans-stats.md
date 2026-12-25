### Highlights

- Plans say why they exist, open the conversation they came from, and start a task that is ready.
- Stats count the last 24 hours, 7 days or 30 days, whichever you choose.

### New

- A plan shows the first paragraph of its spec as its reason, in the list and on its page.
- **Open the conversation** on a plan goes to the bot or session it was made in. Plans kept outside the repo remember it from now on; older ones do not have it.
- **Start** on a plan's task opens a new session with the task written, as on the Board. A task that cannot start says which one it waits for, on both pages.
- Stats have a switch for 24 hours, 7 days and 30 days. Every number follows it or says what it covers, days begin at midnight where you are, and a line says so when the record starts later than the period. The choice is kept, and Usage opens on the same one.
- `/stats` in the terminal counts the same periods: press `p`.

### Fixed

- "Done" in Stats counted a pull request twice when it got ready and merged.
- Stats of one project showed none of the workers started in it.
- How long a task took, its title and its checks no longer go missing when it began before the period.
- On a phone the chart of workers started showed half of the time it said.

### Details

- `GET /v1/stats?period=24h|7d|30d` (24h by default, 400 for another) and `?tz=<zone>` there, on `/v1/usage` and on `/v1/usage/life`; without a zone, or with one it does not know, days are the daemon's. 7 and 30 days are local days, today included, as Usage counts them. The report adds `period`, `from`, `note`, `launched` (slots of 15 minutes, 2 or 8 hours) and `sessions` (started, cost and tokens in the period, from the usage events). Each count is compared with the same stretch one period earlier, only when the record holds it.
- The daily cap and the spend against it stay on the daemon's own day.
- Stats read at most 60,000 events of the last 60 days; `stats.Snapshot.History` is gone, `Events` holds them all.
- `api.PlanInfo` adds `why`, `session` and `project`. `smithy task-dir` writes the daemon session it runs in to `.session` in a plan folder under `~/.smithy/plans`; the first one stays.
