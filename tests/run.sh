#!/usr/bin/env bash
# Runs every offline test. `tools/scripts/drill.sh` (live agent runs) is separate and optional.
set -uo pipefail
cd "$(dirname "$0")/.."
rc=0
# Tests never touch the user's real ~/.smithy (events, cards, notify state).
home="$(mktemp -d)"; export SMITHY_HOME="$home" WARDEN_HOME="$home/warden"; trap 'rm -rf "$home"' EXIT
# One build of the smithy binary for every test (the launcher would build or download it per call).
if [ -z "${SMITHY_BIN:-}" ]; then
  out="$(mktemp -d)"; trap 'rm -rf "$out" "$home"' EXIT
  go build -trimpath -o "$out/smithy" ./apps/cli/cmd/smithy || exit 1
  export SMITHY_BIN="$out/smithy"
fi
# The first run's output is kept: a failure that passes when run again still shows what failed.
if [ -z "${SKIP_GO_TEST:-}" ]; then
  gotest="$(mktemp)"
  go test ./... >"$gotest" 2>&1 || { grep -vE '^(ok|\?) ' "$gotest"; rc=1; }
  rm -f "$gotest"
fi
go run ./tools/sync-shared --check || rc=1
go run ./tools/gen-ts --check || rc=1
go run ./tools/changes check || rc=1
# golangci-lint runs when installed; CI pins the version (GOLANGCI_LINT_VERSION) and always runs it.
if [ -z "${SKIP_GO_LINT:-}" ]; then
  GOLANGCI_LINT_VERSION=2.15.0
  if command -v golangci-lint >/dev/null 2>&1; then
    have="$(golangci-lint version --short 2>/dev/null)"
    [ "${have#v}" = "$GOLANGCI_LINT_VERSION" ] || echo "note: golangci-lint $have here, CI pins $GOLANGCI_LINT_VERSION" >&2
    golangci-lint run ./... || rc=1
  else
    echo "note: golangci-lint not installed; CI runs it (v$GOLANGCI_LINT_VERSION)" >&2
  fi
fi
# SKIP_SKILL_TESTS: CI's skills job runs the skill lint and per-skill tests instead.
skill_dirs=" $(tests/skills.sh --dirs) "
[ -n "${SKIP_SKILL_TESTS:-}" ] || SKILL_TESTS=1 tests/skills.sh || rc=1
for t in tests/*/run.sh; do
  d="${t#tests/}"; d="${d%/run.sh}"
  [[ "$skill_dirs" == *" $d "* ]] && continue
  bash "$t" || rc=1
done
exit $rc
