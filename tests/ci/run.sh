#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

expect() {
  local expected=$1 actual
  shift
  actual=$(printf '%s\0' "$@" | bash scripts/ci-scope.sh)
  if [[ $actual != "$expected" ]]; then
    printf 'Paths: %s\nExpected:\n%s\nActual:\n%s\n' "$*" "$expected" "$actual" >&2
    return 1
  fi
}

expect $'go=false\nweb=false\nskills=false\nlauncher=false' changes/example.md docs/adr/example.md
expect $'go=false\nweb=false\nskills=true\nlauncher=false' skills/hush/SKILL.md
expect $'go=false\nweb=false\nskills=false\nlauncher=false' apps/shell/src-tauri/src/main.rs
expect $'go=false\nweb=true\nskills=true\nlauncher=false' 'web/a b.ts' skills/smelt/SKILL.md
expect $'go=true\nweb=true\nskills=false\nlauncher=false' internal/web/web.go
expect $'go=true\nweb=false\nskills=false\nlauncher=false' cmd/smithy/main.go
expect $'go=true\nweb=false\nskills=false\nlauncher=true' shared/smithy.cmd
expect $'go=true\nweb=true\nskills=true\nlauncher=true' .github/workflows/check.yml
expect $'go=true\nweb=true\nskills=true\nlauncher=true' new-component/README.md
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
bash scripts/verify-release-checks.sh tagged parent
if bash scripts/verify-release-checks.sh tagged; then
  echo 'a warm-only run cannot qualify a release' >&2
  exit 1
fi
