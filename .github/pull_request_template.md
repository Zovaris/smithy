## Why

<!-- The problem or goal, and what changes for someone using the skills. -->

## What changed

<!-- 3 to 5 bullets about behaviour, not files. -->

## Testing

<!-- Commands run and their result (`bash tests/run.sh`, receipts from `smithy receipt list --md`). -->

## Checklist

- [ ] Fragment `changes/<id>.md` (not a CHANGELOG.md edit; see changes/README.md)
- [ ] `bash tests/skills.sh` green after skill text edits
- [ ] `go run ./tools/sync-shared` run if `tools/launcher/` changed
