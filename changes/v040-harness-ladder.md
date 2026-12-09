### New

- Qwen Code (`qwen`, ACP and `-p`) and FreeHand (`freehand`, ACP and `-p`) are supported harnesses. FreeHand has no sandbox or approvals, so it refuses read-only runs.
- A third rung for terminal-only harnesses: `AGENT_PROTOCOL=pty` runs the CLI in a pseudo-terminal and reports working, waiting and done to the daemon at `POST /v1/hooks/<task>` with a token that belongs to that one task and dies when the task is done.

### Details

- The agent catalog records each harness's rung (acp, headless or pty) and only the fields that differ: ACP command, headless argv, JSON flag, resume flag and hook installer.
