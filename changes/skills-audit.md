### New

- The skills know routines and bots: ask any agent for something regular, or for a bot, and it sets it up in smithy.

### Fixed

- A warden worker started for a hard task runs on the strong model it was given. In the background it ran on the cheapest one with that role.
- `smithy agent --model` takes the model as `smithy route` and `smithy roster` print it. The agent used to get a name it does not know.
- "use-smithy setup" asks the two or three settings that have no default. It asked for every unset one, which had grown to more than fifty.
- In a bot's chat, the skills merge with the tool that checks and asks, and come back when the checks end, as the bot's own instructions say.
- In Codex, refine starts only when you ask for it.

### Details

- Skills audited against v0.33 (every command, flag, setting and file they name, by script): the queue of spawned agents is `roster.limits.max_running`, `smithy help --all` lists every command, Cursor's CLI is `cursor-agent`, facts about you go to smithy's memory, keys only through `smithy auth set`, and `agent.permissions bypass` turns the unattended guard off.
- Milestone review topics no longer assume smithy's own repo. The harness table keeps only what differs between harnesses.
- `smithy help auto` names the state `ready`, and `smithy help mcp` the tools of a bot's session.
