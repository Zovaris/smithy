#!/usr/bin/env bash
# The real image with a bot in Discord: it talks, builds, asks before a merge, merges by itself in auto
# mode, and files an issue that a person approves in Linear and smithy builds. The container is re-created
# in the middle of the conversation. Real: the
# image, deploy/docker/compose.yaml, the daemon, `smithy agent`, git and gh. Simulated: Discord, Linear
# and GitHub (apps/cli/internal/x/testkit/fakes) and the agent CLI (agent.sh). It needs Docker and Go,
# no account and no token; the containers have no way out to the internet.
# Not in tests/run.sh: about 50 s, plus 2 minutes for the first build. It removes its containers and
# volumes and keeps the image, smithy-e2e. Usage: tests/docker/e2e.sh
#   E2E_AGENT=codex  the CLI the stand-in plays (default claude)
#   E2E_KEEP=1       leave the containers up to look at
#   E2E_NO_BUILD=1   use the image of the last run
#   E2E_NAME=<name>  its project and image (default smithy-e2e); two runs at once need two names
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd -P)"
E2E_DIR="$(mktemp -d "${TMPDIR:-/tmp}/smithy-e2e.XXXXXX")"
export E2E_DIR E2E_AGENT="${E2E_AGENT:-claude}" E2E_NAME="${E2E_NAME:-smithy-e2e}" SMITHY_SOURCE=checkout
export SMITHY_IMAGE="$E2E_NAME" SMITHY_HOME="$E2E_DIR/home" # nothing on this machine reads or writes the real one
unset GH_TOKEN SMITHY_WORK SMITHY_REPO
dc() { docker compose -p "$E2E_NAME" --env-file /dev/null -f "$root/deploy/docker/compose.yaml" -f "$root/tests/docker/e2e.compose.yaml" "$@"; }
finish() {
  rc=$?
  if [ "$rc" != 0 ]; then echo "--- journal"; ctl journal || true; echo "--- agent runs"; runs || true; echo "--- daemon"; dc logs --no-log-prefix --tail 40 smithy || true; fi
  if [ -z "${E2E_KEEP:-}" ]; then docker rm -fv "$E2E_NAME-port" >/dev/null 2>&1 || true; dc down -v --remove-orphans >/dev/null 2>&1 || true; rm -rf "$E2E_DIR"; fi
  exit "$rc"
}
[ -z "$(dc ps -aq)" ] || { echo "FAIL: $E2E_NAME has containers already: another run, or one kept with E2E_KEEP. Set E2E_NAME, or remove them." >&2; rm -rf "$E2E_DIR"; exit 1; }
trap finish EXIT

in_smithy() { dc exec -T smithy "$@"; }
# ctl <path> [name=value...]: the fakes' control port; with values it posts them.
ctl() {
  local path=$1 args=(); shift
  for kv in "$@"; do args+=(--data-urlencode "$kv"); done
  dc exec -T fakes curl -fsS "${args[@]+"${args[@]}"}" "http://127.0.0.1:8080/$path"
}
runs() { in_smithy sh -c 'cat ~/.smithy/agent-runs 2>/dev/null' | cut -d ' ' -f 2- | paste -sd, -; }
die() { echo "FAIL: $*" >&2; exit 1; }
step() { printf '%s  %s\n' "$(date -u +%H:%M:%S)" "$*"; }
# until_ok <what> <command...>: waits up to 90 s for the command to succeed.
until_ok() {
  local what=$1; shift
  for _ in $(seq 180); do if "$@" >/dev/null 2>&1; then return; fi; sleep 0.5; done
  die "timed out: $what"
}
posted() { ctl posts | grep -F "$1" | grep -qF -- "$2"; }    # <channel> <text>
issue() { ctl issues | grep -qF -- "$1"; }
count() { ctl posts | grep -cF -- "$1" || true; }
want_runs() { [ "$(runs)" = "$1" ] || die "agent runs: $(runs), want $1"; }
recreate() {
  local was; was=$(dc ps -q smithy)
  dc up -d --force-recreate --no-deps smithy >/dev/null 2>&1
  [ "$(dc ps -q smithy)" != "$was" ] || die "the container was not re-created"
  until_ok "the bot is back" ctl connected
}
# polled counts the polls of Linear so far; polls <n> waits for n more.
polled() { in_smithy sh -c 'grep -c "\"kind\":\"poll\"" ~/.smithy/events.jsonl' 2>/dev/null || true; }
polls() { local to=$(( $(polled) + $1 )); until_ok "$1 polls" eval '[ "$(polled)" -ge '"$to"' ]'; }

chat=1310000000000000123 alerts=1310000000000000456 me=1310000000000000789
discord_key=AAAAAAAAAAAAAAAAAAAAAAAA.AbCdEf.bbbbbbbbbbbbbbbbbbbbbbbbbbb

[ -n "${E2E_NO_BUILD:-}" ] || { step "build the image from this checkout"; dc build -q smithy; }
arch=$(docker version --format '{{.Server.Arch}}')
(cd "$root" && go build -o "$E2E_DIR/certs" ./apps/cli/internal/x/testkit/fakes &&
  GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -o "$E2E_DIR/fakes" ./apps/cli/internal/x/testkit/fakes)
"$E2E_DIR/certs" certs "$E2E_DIR"
cp "$root/tests/docker/agent.sh" "$E2E_DIR/agent.sh"
chmod 755 "$E2E_DIR" # mktemp made it private; the container's user reads the CA through it
git init -q --bare -b main "$E2E_DIR/git/acme/shop.git"
git init -q -b main "$E2E_DIR/seed"
echo '# shop' > "$E2E_DIR/seed/README.md"
git -C "$E2E_DIR/seed" add README.md
git -C "$E2E_DIR/seed" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm 'chore: start'
git -C "$E2E_DIR/seed" push -q "$E2E_DIR/git/acme/shop.git" main

step "set it up as docs/docker.md says"
dc down -v --remove-orphans >/dev/null 2>&1 || true
dc up -d >/dev/null 2>&1
until_ok "the daemon" in_smithy curl -fsS http://127.0.0.1:7477/v1/hello
in_smithy smithy config set auto.agent "$E2E_AGENT"
in_smithy git clone -q https://github.com/acme/shop.git /work/shop
export SMITHY_REPO=/work/shop
dc rm -sfv smithy >/dev/null 2>&1 # with the unnamed volume that the new setting no longer uses
dc up -d >/dev/null 2>&1
until_ok "the daemon" in_smithy curl -fsS http://127.0.0.1:7477/v1/hello
printf %s "$discord_key" | in_smithy smithy auth set discord
in_smithy smithy config set connect.channels '[
  {"name": "smithy", "app": "discord", "channel": "'$chat'", "mode": "chat", "project": "/work/shop", "users": ["'$me'"]},
  {"name": "alerts", "app": "discord", "channel": "'$alerts'", "mode": "notify", "users": ["'$me'"]}
]'
in_smithy smithy config set auto.sources linear
in_smithy smithy config set linear.team TK
in_smithy smithy config set auto.statuses Approved
in_smithy smithy config set auto.every 2 # the guide keeps 60
in_smithy smithy config set ci.none true # these pull requests have no checks
in_smithy smithy auto on
until_ok "the bot" ctl connected
in_smithy sh -c 'curl -fsS http://127.0.0.1:7477/ | grep -q "/assets/"' || die "the web app is the placeholder"
doctor=$(in_smithy smithy doctor || true)
grep -q "auto.statuses: Approved" <<<"$doctor" || die "doctor: $doctor"
in_smithy sh -c 'test -f ~/.claude/skills/tend/SKILL.md && test -f ~/.agents/skills/tend/SKILL.md' || die "no skills"
in_smithy sh -c 'echo "<h1>hi</h1>" > /tmp/hi.html && node ~/.claude/skills/design-atlas-studio/scripts/shot.mjs file:///tmp/hi.html --local --widths 390 --out /tmp/shot >/dev/null && ls /tmp/shot/*.png' || die "Design Atlas cannot take a capture"

step "a published port serves this machine and nothing over a network"
docker rm -fv "$E2E_NAME-port" >/dev/null 2>&1 || true
docker run -d --name "$E2E_NAME-port" -p 127.0.0.1:0:7477 "$SMITHY_IMAGE" >/dev/null
port=$(docker port "$E2E_NAME-port" 7477/tcp | sed 's/.*://')
until_ok "the published port" curl -fsS "http://127.0.0.1:$port/v1/hello"
token=$(docker exec "$E2E_NAME-port" cat /home/smithy/.smithy/daemon.token)
code() { "$@" -s -m 5 -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $token" || true; }
[ "$(code curl "http://127.0.0.1:$port/v1/servers")" = 200 ] || die "this machine is refused"
[ "$(code curl -H "Host: nas.local" "http://127.0.0.1:$port/v1/hello")" = 403 ] || die "a network name is served"
ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$E2E_NAME-port")
other=(docker run --rm --entrypoint curl "$SMITHY_IMAGE" -H "Host: 127.0.0.1")
[ "$(code "${other[@]}" "http://$ip:7477/v1/servers")" = 403 ] || die "another address is served"
docker rm -fv "$E2E_NAME-port" >/dev/null

step "a message opens a conversation in a thread; a stranger is not heard"
ctl say place=$chat user=666 text="hola from a stranger"
ctl say place=$chat user=$me text="hola"
until_ok "an answer" posted $chat "A footer first."
want_runs talk
thread=$(ctl posts | grep -F "A footer first." | cut -f 2)
[ "$thread" != $chat ] || die "the answer is not in a thread"
said() { ctl posts | awk -F'\t' -v t="$thread" '$2 == t' | grep -qF -- "$1"; } # in the thread

step "it goes on after the container is re-created"
recreate
ctl say place="$thread" user=666 text="and after that, stranger?"
ctl say place="$thread" user=$me text="and after that?"
until_ok "the next answer" said "Then a counter in the footer."
want_runs talk,talk

step "manual mode: it builds, and asks before it merges"
ctl say place="$thread" user=$me text="add a dark mode"
until_ok "the question" said "Merge"
until_ok "its pull request" said "https://github.com/acme/shop/pull/1"
[ "$(ctl pulls | cut -f 2)" = OPEN ] || die "merged without a yes: $(ctl pulls)"
ctl press label="Merge it" user=666
polls 1
[ "$(ctl pulls | cut -f 2)" = OPEN ] || die "a stranger merged it"
ctl press label="Merge it" user=$me
until_ok "the merge" eval '[ "$(ctl pulls | cut -f 2)" = MERGED ]'
until_ok "it is told" said "Merged"

step "auto mode: a change is built and merged with no yes"
in_smithy smithy config set auto.merge main
ctl say place="$thread" user=$me text="make it darker"
until_ok "the merge" eval '[ "$(ctl pulls | cut -f 2 | paste -sd, -)" = MERGED,MERGED ]'
until_ok "the answer" said "https://github.com/acme/shop/pull/2"

step "for later: an issue that waits for a person"
ctl say place="$thread" user=$me text="write that down for later"
until_ok "the issue" said "Created TK-1"
polls 3
[ "$(ctl issues | cut -f 1-3)" = "$(printf 'TK-1\tTriage\tintake')" ] || die "issues: $(ctl issues)"
want_runs talk,talk,make,change,issue

step "a routine: on with a button, and each run answers in a thread of its own"
ctl say place="$thread" user=$me text="tell me what merged every morning"
until_ok "the question" said "Turn on the routine digest?"
in_smithy smithy cron list | grep -q digest && die "the routine is there without a yes"
ctl press label="Turn it on" user=$me
until_ok "it is on" said "The routine digest is on."
in_smithy smithy cron run digest
until_ok "what it says" posted $chat "Two pull requests merged."
said "Two pull requests merged." && die "it answered in the thread it was asked for in"
in_smithy smithy cron add quiet --prompt "Look around" --when "daily at 9:00" --channel smithy
in_smithy smithy cron run quiet
until_ok "a quiet run" eval 'in_smithy smithy cron history quiet | grep -q ok'
polls 2
ctl posts | grep -q "Nothing new" && die "a run with nothing to tell was posted"

step "approved in Linear, it is built up to its pull request, which stays the person's"
ctl edit id=TK-1 old="too bright" new="too bright at night"
ctl move id=TK-1 state=Approved
until_ok "its alert" posted $alerts "https://github.com/acme/shop/pull/3"
until_ok "the issue in review" eval '[ "$(ctl issues | cut -f 2)" = "In Review" ]'
[ "$(ctl pulls | tail -n 1 | cut -f 2,4)" = "$(printf 'OPEN\tmain')" ] || die "pull requests: $(ctl pulls)"
ctl merge n=3
until_ok "the issue is done" eval '[ "$(ctl issues | cut -f 2)" = Done ]'
want_runs talk,talk,make,change,issue,ask-routine,routine,routine,build
[ -z "$(ctl unknown)" ] || die "requests the fakes do not know: $(ctl unknown)"

echo; echo "what the fakes saw:"; ctl journal
echo; echo "what the bot wrote (channel, place, text):"; ctl posts
echo; echo "docker e2e: passed in ${SECONDS}s"
