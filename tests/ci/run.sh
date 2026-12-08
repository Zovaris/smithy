#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

expect() {
  local expected=$1 actual
  shift
  actual=$(printf '%s\0' "$@" | bash tools/scripts/ci-scope.sh)
  if [[ $actual != "$expected" ]]; then
    printf 'Paths: %s\nExpected:\n%s\nActual:\n%s\n' "$*" "$expected" "$actual" >&2
    return 1
  fi
}

expect $'go=false\nweb=false\nskills=false\nlauncher=false' changes/example.md docs/adr/example.md
expect $'go=false\nweb=false\nskills=true\nlauncher=false' skills/hush/SKILL.md
expect $'go=false\nweb=false\nskills=false\nlauncher=false' apps/desktop/src-tauri/src/main.rs
expect $'go=false\nweb=true\nskills=true\nlauncher=false' 'apps/web/a b.ts' skills/smelt/SKILL.md
expect $'go=true\nweb=true\nskills=false\nlauncher=false' internal/web/web.go
expect $'go=true\nweb=false\nskills=false\nlauncher=false' cmd/smithy/main.go
expect $'go=true\nweb=false\nskills=false\nlauncher=true' tools/launcher/smithy.cmd
expect $'go=true\nweb=true\nskills=true\nlauncher=true' .github/workflows/check.yml
expect $'go=true\nweb=true\nskills=true\nlauncher=true' new-component/README.md
echo 'CI path checks: ok'
