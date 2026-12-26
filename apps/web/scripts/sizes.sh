#!/usr/bin/env bash
# Control size check (apps/web/scripts/sizes.mjs): every route of the web UI at 1440 and 390 wide, on a
# throwaway SMITHY_HOME and `smithy daemon --demo` with one project and a few sessions. Every
# visible control must be 32px tall.
# Needs the web build (apps/cli/internal/surface/web/dist/app) and Playwright's chromium (npx playwright install
# chromium in apps/web/); without them it skips with a note, unless SMITHY_REQUIRE_SIZES=1 (CI).
# DEMO_CHROME=<browser path> uses an installed browser instead of Playwright's chromium.
# SIZES_BROWSER=webkit runs the same walk in Playwright's WebKit (Safari's engine): it needs
# npx playwright install webkit.
set -uo pipefail
root="$(cd "$(dirname "$0")/../../.." && pwd)"
skip() {
  [ -n "${SMITHY_REQUIRE_SIZES:-}" ] && { echo "FAIL: control size check cannot run: $*" >&2; exit 1; }
  echo "note: control size check skipped: $*" >&2
  exit 0
}
[ -f "$root/apps/cli/internal/surface/web/dist/app/index.html" ] || skip "no web build (cd apps/web && npm run build)"
[ -d "$root/apps/web/node_modules/playwright" ] || skip "no apps/web/node_modules (cd apps/web && npm ci)"
engine="${SIZES_BROWSER:-chromium}"
if [ -z "${DEMO_CHROME:-}" ] || [ "$engine" != chromium ]; then
  (cd "$root/apps/web" && node -e 'const fs=require("fs");process.exit(fs.existsSync(require("playwright")[process.argv[1]]?.executablePath() ?? "")?0:1)' "$engine") ||
    skip "no Playwright $engine (cd apps/web && npx playwright install $engine)"
fi
work="$(mktemp -d)"
trap '"$work/bin/smithy" stop >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/home" "$work/repo"
(cd "$root" && go build -trimpath -o "$work/bin/smithy" ./apps/cli/cmd/smithy) || exit 1
# A stand-in claude so the demo daemon has one agent ready; --demo never runs it.
printf '#!/bin/sh\necho "claude 2.0.0 (stand-in)"\n' >"$work/bin/claude" && chmod +x "$work/bin/claude"
export SMITHY_HOME="$work/home" PATH="$work/bin:$PATH"
# A free port, not a fixed one: two checkouts running the tests at once (or a daemon left from an
# earlier run) held 7598, and the second daemon exited before it listened.
port="${SIZES_PORT:-$(node -e 'const s=require("net").createServer().listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})')}"
smithy daemon --bg --demo --port "$port" --mode linger --linger 10m >/dev/null ||
  { cat "$SMITHY_HOME/daemon.log" >&2 2>/dev/null; exit 1; }
url="$(smithy web </dev/null)"
token="${url##*token=}"
api() { curl -fsS -H "Authorization: Bearer $token" -H "Content-Type: application/json" -X "$1" "http://127.0.0.1:$port$2" -d "$3"; }
repo="$(cd "$work/repo" && pwd -P)"
# A git history, so /commits and a commit's diff are measured too.
g() { git -C "$repo" -c user.name=size -c user.email=size@example.com -c commit.gpgsign=false "$@" >/dev/null; }
g init -q -b main && printf 'one\n' >"$repo/a.txt" && g add -A && g commit -q -m "first" &&
  printf 'two\n' >"$repo/a.txt" && g commit -q -am "second" && g tag v1 || exit 1
api PUT /v1/setup/default '{"agent":"claude"}' >/dev/null || exit 1
# The first questions stand before the home; the walk shows them by themselves (sizes.mjs).
api PUT /v1/settings/you.asked '{"value":"true"}' >/dev/null || exit 1
api POST /v1/projects "{\"dir\":\"$repo\"}" >/dev/null || exit 1
# One custom API provider, so its row's buttons are measured too.
api PUT /v1/settings/provider.demo.url '{"value":"https://api.example.com/v1"}' >/dev/null || exit 1
api PUT /v1/settings/provider.demo.protocol '{"value":"openai"}' >/dev/null || exit 1
for i in 1 2 3; do
  id="$(api POST /v1/sessions "{\"agent\":\"claude\",\"dir\":\"$repo\",\"message\":\"size check session $i\"}" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')"
  [ "$i" = 1 ] || api POST "/v1/sessions/$id/stop" '{}' >/dev/null
done
(cd "$root/apps/web" && node scripts/sizes.mjs "$url" ${SIZES_SHOTS:+"$SIZES_SHOTS"})
