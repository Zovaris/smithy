### Highlights

- A chat now keeps one session of its agent from message to message, instead of starting a new one each time with the whole conversation pasted in. Measured with Claude Code on a short conversation, a follow-up message wrote about 35 tokens to the cache instead of about 6,700.

### Fixed

- The Docker image installed an old OpenCode package that smithy could not start. It now installs `@opencode/cli`.

### Details

- `smithy agent --resume <session>` continues a session of the harness, and a run with `--log <file>` leaves its id in `<file>.session`. Exit code 76 means the session could not be continued and nothing ran. Works with Claude Code, OpenCode, Codex and agents over ACP that offer `session/resume` or `session/load`; the others still get the conversation in the prompt.
- A chat with no agent chosen (`session.agent` unset) continues too: smithy now names the installed CLI it runs, so it also shows that agent's tool calls and usage.
- A new harness session starts when the old one is gone, when the agent, model, folder or instructions change, and after a compaction.
- The cost of a turn in a continued session is the turn's own, not the session's total.
