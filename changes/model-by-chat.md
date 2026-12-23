### New

- Say in a chat which model does the work, in your own words: "go on with Opus 5.6", "build this with OpenCode and DeepSeek Flash 4.1". smithy finds it among the models of the agents on this machine, and asks when none or several fit.
- A conversation can go on with another model or another agent, in the same thread and knowing what was said.
- The plan of a chat idea says which model builds it when you named one, so Approve covers it.

### Details

- New setting `auto.model` (`<agent>:<model>[#low|#medium]`, your user settings only): the model of every worker auto mode launches. A model chosen for one idea wins over it, and both win over the roster, the `model:` labels and `auto.retry_stronger`.
- `batch.json` items show the choice as `pick`; `smithy agent` applies it and `smithy brief --subagent` refuses such an item.
- The MCP tool `model` exists only in the session of a chat thread. Workers, planners, child sessions and nested agents do not get it, and a model named in an issue or a task file never counts.
