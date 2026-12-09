### New

- Roster tier `top` above strong, for decisions only: `decide` and `smithy consult` resolve at top, else strong (logged); no other role ever picks a top model. Old `judge` and `roles.decisions` migrate to top, onboarding asks for a top model, and the web tier picker offers it.

### Fixed

- A spawned task proves who it is with a token its runner issues; a process inside a task without it is refused instead of becoming a root, and cancel, answer, get, await and ask-parent reach only the caller's own subtree.
- Agents can no longer change `session.max`, `auto.max_per_day`, `auto.merge` or notification targets through `config_set`.
- Spawned tasks walk their model's fallback chain inside the same task on a usage limit, quota or auth error, and record each try in the task's attempts.
- Concurrent spawns no longer launch a task twice or run more than `roster.limits.max_running`; dead runners free their slot without an await; a spawn under a finished parent is rejected.
- Spawned tasks show live in the web UI, keep working across a daemon restart while their runner runs, and end as done, failed or cancelled; their sessions are titled by the brief.
- PTY turns get their status hook token from the daemon; hooks only write status for known sessions.
- Two forgets in one reply both revert when the provider rejects the history.
- A roster migration that fails says so instead of silently doing nothing; duplicate chain entries no longer break it.
- `smithy roster resolve <unknown role>` is a usage error (exit 2), `smithy onboard --detect` prints readable tiers and says when there is nothing to propose, and the Roster screen header says changes keep on Save roster.
