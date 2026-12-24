### New

- Say in a chat which model does the work, in your own words: "go on with Opus 5.6", "use OpenCode with DeepSeek Flash 4.1 from now on". smithy finds it among the models of the agents on this machine, and asks when none or several fit.
- A conversation can go on with another model or another agent, in the same thread and knowing what was said.

### Details

- New setting `auto.model` (`<agent>:<model>[#low|#medium]`, your user settings only): the model of every worker auto mode launches. It wins over the roster, the `model:` labels and `auto.retry_stronger`.
- `batch.json` items show the choice as `pick`; `smithy agent` applies it and `smithy brief --subagent` refuses such an item.
- The MCP tool `model` exists only in the session of a chat thread. Workers, child sessions and nested agents do not get it, and a model named in an issue or a task file never counts.
