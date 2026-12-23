# Agent instructions

- Rules for changes live in [CONTRIBUTING.md](CONTRIBUTING.md): Go standard library only (except `apps/cli/internal/surface/tui`: Charm v2 libs; SQLite, the Anthropic SDK, code mode: ADRs 0009, 0012, 0013; `apps/web/` is Node plus bun for checks, ADR 0010/0011: its build `apps/cli/internal/surface/web/dist/app` is not committed; without it the binary serves a placeholder), edit the
  launcher in `tools/launcher/` then `go run ./tools/sync-shared`, a `changes/<id>.md` fragment (never edit CHANGELOG.md).
- Run `bash tests/run.sh` before pushing; `bash tests/skills.sh` after any skill text edit.
- Branches come from `smithy names branch`; `main` is protected (PRs with green CI only).
- Large or exploratory work merges into a `release/*` branch the maintainer reviews, never straight
  to `main`.
- Warden offers its milestone review (`skills/warden/references/milestone.md`) when a milestone
  batch merges. In this repo the maintainer's standing answer is 1 round before a release; merge
  its fixes first.
- Skill text and outputs are in English. Never add a feature for its own sake: it must fit the
  few-concepts, evidence-over-claims, user-decides standard.
