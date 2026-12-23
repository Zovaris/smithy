#!/usr/bin/env bash
# Offline tests for deploy/docker: the entry point against a fake smithy, and no secret in the
# compose file or the env example; and the real daemon with the image's opt-in, asked from this machine
# and over its network address. e2e.sh builds and runs the image (needs Docker; by hand).
set -uo pipefail
D="$(cd "$(dirname "$0")/../../deploy/docker" && pwd -P)"
pass=0; fail=0
t() { if eval "$2" >/dev/null 2>&1; then pass=$((pass+1)); else fail=$((fail+1)); echo "FAIL: $1"; fi; }
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
mkdir -p "$T/bin" "$T/home/.local/share/smithy"
cat > "$T/bin/smithy" <<'FAKE'
#!/bin/sh
echo "$*" >> "$HOME/calls"
case "$1" in
  skills) exit "${FAKE_SKILLS:-0}" ;;
  daemon) echo "pid $$"; [ -z "${FAKE_WAIT:-}" ] || { trap 'exit 7' TERM; : > "$HOME/up"; while :; do sleep 0.1; done; }; exit "${FAKE_EXIT:-0}" ;;
esac
FAKE
# macOS has no timeout(1); the image does.
printf '#!/bin/sh\nshift\nexec "$@"\n' > "$T/bin/timeout"
chmod +x "$T/bin/smithy" "$T/bin/timeout"
run() { env HOME="$T/home" PATH="$T/bin:$PATH" "$D/entrypoint.sh" "$@"; }
calls() { cat "$T/home/calls" 2>/dev/null; }
reset() { rm -f "$T/home/calls" "$T/home/up" "$T/home/.local/share/smithy/skills-installed"; }

t "another command installs nothing" 'run smithy version && [ "$(calls)" = version ]'
reset
t "a failed install still starts the daemon" 'FAKE_SKILLS=1 run smithy daemon && [ "$(calls | tr "\n" ,)" = "skills install,daemon," ]'
t "the next start tries again" 'run smithy daemon && [ "$(calls | grep -c "skills install")" = 2 ]'
t "a restart does not install twice" 'run smithy daemon && [ "$(calls | grep -c "skills install")" = 2 ] && [ "$(calls | grep -c daemon)" = 3 ]'
t "the exit code is the daemon's" 'FAKE_EXIT=3 run smithy daemon; [ $? = 3 ]'
t "a signal reaches the daemon, which replaces the script" '
  FAKE_WAIT=1 HOME="$T/home" PATH="$T/bin:$PATH" "$D/entrypoint.sh" smithy daemon > "$T/out" & p=$!
  for _ in $(seq 100); do [ -e "$T/home/up" ] && break; sleep 0.1; done
  kill -TERM $p; wait $p; [ $? = 7 ] && [ "$(cat "$T/out")" = "pid $p" ]'

reset
t "an image of a checkout copies its own skills over old ones" '
  own="$T/home/.local/share/smithy/checkout-skills"
  mkdir -p "$own/tend" "$T/home/.claude/skills/tend" "$T/home/.claude/skills/mine"
  echo new > "$own/tend/SKILL.md"; echo old > "$T/home/.claude/skills/tend/gone.md"
  run smithy daemon && [ "$(calls)" = daemon ] && [ -d "$T/home/.claude/skills/mine" ] &&
    [ ! -e "$T/home/.claude/skills/tend/gone.md" ] && [ "$(cat "$T/home/.claude/skills/tend/SKILL.md" "$T/home/.agents/skills/tend/SKILL.md")" = "$(printf "new\nnew")" ]'
reset
t "the skills the image adds are copied next to smithy's" '
  mkdir -p "$T/extra/design-atlas-ui" && echo atlas > "$T/extra/design-atlas-ui/SKILL.md"
  SMITHY_EXTRA_SKILLS="$T/extra" run smithy daemon && [ -f "$T/home/.claude/skills/tend/SKILL.md" ] &&
    [ "$(cat "$T/home/.claude/skills/design-atlas-ui/SKILL.md" "$T/home/.agents/skills/design-atlas-ui/SKILL.md")" = "$(printf "atlas\natlas")" ]'
reset
t "an image without them starts the same" 'SMITHY_EXTRA_SKILLS="$T/none" run smithy daemon && [ "$(calls)" = daemon ]'
t "a release is the default source" 'grep -qx "ARG SMITHY_SOURCE=release" "$D/Dockerfile"'

secret='(TOKEN|KEY|SECRET|PASSWORD)[A-Z_]*["'"'"']?[[:space:]]*[:=][[:space:]]*[^[:space:]]'
t "the env example sets nothing" '! grep -qvE "^(#|$)" "$D/.env.example"'
t "no secret value in the env example" '! grep -E "^# ?[A-Z_]+=" "$D/.env.example" | grep -qE "$secret"'
t "the compose file gives no secret a value" '! grep -vE "^ *#|environment: GH_TOKEN$" "$D/compose.yaml" | grep -qE "$secret"'
t "the compose file publishes only on loopback" '! grep -E "^ *#? *- .*:7477\"?$" "$D/compose.yaml" | grep -qv "127\.0\.0\.1:"'
t ".env is ignored by git" 'git -C "$D" check-ignore -q .env && ! git -C "$D" check-ignore -q .env.example'

# The real daemon, listening as in the image. The port is plain HTTP: this machine is served at
# 127.0.0.1, and a request that arrives on a network address is refused, whatever Host it claims.
if [ -z "${SMITHY_BIN:-}" ]; then
  (cd "$D/../.." && go build -trimpath -o "$T/smithy" ./apps/cli/cmd/smithy) || exit 1
  SMITHY_BIN="$T/smithy"
fi
H="$T/daemon"; mkdir -p "$H"
env HOME="$H" SMITHY_HOME="$H/.smithy" SMITHY_DAEMON_LISTEN_ALL=1 "$SMITHY_BIN" daemon --port 0 > "$T/daemon.log" 2>&1 & daemon=$!
trap 'kill $daemon 2>/dev/null; wait $daemon 2>/dev/null; rm -rf "$T"' EXIT
for _ in $(seq 100); do [ -s "$H/.smithy/daemon.json" ] && break; sleep 0.1; done
port="$(sed -n 's/.*"addr": "127.0.0.1:\([0-9]*\)".*/\1/p' "$H/.smithy/daemon.json")"
lan="$( (ip -4 addr 2>/dev/null || ifconfig) | awk '$1 == "inet" && $2 !~ /^127\./ { sub("/.*", "", $2); print $2; exit }')"
code() { curl -s -m 5 -o "$T/body" -w '%{http_code}' -H "Authorization: Bearer $(cat "$H/.smithy/daemon.token")" "$@"; }
t "this machine reaches the published port at 127.0.0.1" '[ "$(code "http://127.0.0.1:$port/v1/servers")" = 200 ]'
t "a network name is refused before any token is asked for" '[ "$(code -H "Host: nas.local:7477" "http://127.0.0.1:$port/v1/hello")" = 403 ] && grep -q "smithy remote on --tailnet" "$T/body"'
if [ -n "$lan" ]; then
  t "a network address is refused" '[ "$(code "http://$lan:$port/v1/servers")" = 403 ]'
  t "a network peer is refused with a loopback Host too" '[ "$(code -H "Host: 127.0.0.1" "http://$lan:$port/v1/servers")" = 403 ]'
fi
t "the docs publish the port only on loopback" '! grep -hE "^ *(docker run .*)?-p [^ ]*7477" "$D/README.md" "$D/../../docs/docker.md" | grep -v " 127\.0\.0\.1:"'

echo "docker: $pass passed, $fail failed"
[ "$fail" = 0 ]
