### New

- Spawn depth is set from Settings → Roster, `smithy roster limits max_depth=N` or `PUT /v1/roster`, and only takes 1 to 5 (default 3, was 1 to 10); every entry point refuses a value outside it with the range.

### Details

- README and docs now describe v0.31: the roster, roles and the top tier, the spawn/await/get/cancel task tree, `max_depth`, `session.max` and `auto.max_per_day` (including 0), the harness ladder with Qwen Code and FreeHand, deep agent trees, the Roster screen, `smithy onboard` and `smithy guide`, and the API loop's `forget_results`, compaction and time cap.
- `docs/model-roles.md` is now `docs/roster.md`; the judge tier and the `models.*` and `roles.*` keys are listed as deprecated.
