#!/usr/bin/env bash
# The routing in .github/ci-paths.yml: which check.yml jobs a pull request touching these paths runs.
set -euo pipefail
cd "$(dirname "$0")/../.."

expect() {
  local expected=$1 actual
  shift
  actual=$(python3 tests/ci/match.py .github/ci-paths.yml "$@")
  if [[ $actual != "$expected" ]]; then
    printf 'Paths: %s\nExpected:\n%s\nActual:\n%s\n' "$*" "$expected" "$actual" >&2
    return 1
  fi
}

none=$'go=false\nweb=false\nskills=false\nlauncher=false'
all=$'go=true\nweb=true\nskills=true\nlauncher=true'
expect "$none" changes/example.md docs/adr/example.md README.md
expect "$none" apps/desktop/src-tauri/src/main.rs .github/workflows/apps.yml
expect $'go=false\nweb=false\nskills=true\nlauncher=false' skills/hush/SKILL.md skills/smelt/references/plan.md
expect $'go=false\nweb=false\nskills=true\nlauncher=false' tests/tend/run.sh
expect $'go=false\nweb=true\nskills=false\nlauncher=false' 'apps/web/src/a b.ts'
expect $'go=false\nweb=true\nskills=true\nlauncher=false' 'apps/web/a b.ts' skills/smelt/SKILL.md
expect $'go=true\nweb=true\nskills=false\nlauncher=false' apps/cli/internal/surface/web/web.go
expect $'go=true\nweb=false\nskills=false\nlauncher=false' apps/cli/cmd/smithy/main.go
expect $'go=true\nweb=false\nskills=false\nlauncher=true' tools/launcher/smithy.cmd
expect $'go=true\nweb=false\nskills=true\nlauncher=true' skills/tend/scripts/smithy
expect "$all" .github/workflows/check.yml
expect "$all" .github/ci-paths.yml
expect "$all" new-component/README.md
expect "$all" docs/diagram.png
expect "$all" README.md tests/run.sh
echo 'CI path checks: ok'

release_check_tmp=$(mktemp -d)
trap 'rm -rf "$release_check_tmp"' EXIT
cat > "$release_check_tmp/gh" <<'MOCK'
#!/usr/bin/env bash
case "$*" in
  *'workflows/check.yml/runs?head_sha=tagged&status=success'*) printf '101\n' ;;
  *'workflows/check.yml/runs?head_sha=parent&status=success'*) printf '102\n' ;;
  *'actions/runs/101/jobs'*) printf 'warm\n' ;;
  *'actions/runs/102/jobs'*) printf 'scope\ngo\ncheck\n' ;;
  *) exit 1 ;;
esac
MOCK
chmod +x "$release_check_tmp/gh"
export PATH="$release_check_tmp:$PATH" GITHUB_REPOSITORY=test/smithy
bash tools/scripts/verify-release-checks.sh tagged parent
if bash tools/scripts/verify-release-checks.sh tagged; then
  echo 'a warm-only run cannot qualify a release' >&2
  exit 1
fi
