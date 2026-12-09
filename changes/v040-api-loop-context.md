### Added

- The API loop has a `forget_results` tool that drops old tool results by range (restored if the provider rejects the shorter history), optional compaction near the context window and on overflow errors, and a wall-clock cap (`MaxElapsed`) beside `MaxTurns`.
- `smithy bench` gains three long tasks: a multi-file rename, an evaluator split and a three-cause ledger bug.
