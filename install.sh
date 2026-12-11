#!/bin/sh
# Installs the smithy binary that the smithy skills run. Run it yourself, once per version:
#   curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh            # latest
#   curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh -s 0.14.1   # pinned
#   curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh -s -- --update  # same, as an update
#   ... | sh -s -- --no-skills   # binary only, skip `smithy skills install`
#   ... | sh -s -- --server|--client|--both [--yes] [--dry-run]   # pick the role without the question
#   ... | sh -s -- --desktop | --no-desktop | --no-cli   # the desktop app too, or not; --no-cli: the app only
# Installs the smithy binary, then runs `smithy skills install`, which copies the
# skills into every agent it finds. On a terminal it first asks the role: server (the daemon runs
# here as a service, smithy daemon install, plus the skills), client (binary only, it connects to a
# server elsewhere) or both (the default). Before that it asks what to install: the CLI, the skills
# (they need the CLI) and the desktop app (not on --update; the app updates itself). --yes asks
# nothing: CLI and skills, the app only with --desktop; --dry-run prints the plan only.
# Downloads smithy-<os>-<arch>.tar.gz (smithy-windows-amd64.zip) from the GitHub release, checks it
# against the release's checksums.txt and its build attestation (gh), and unpacks smithy, smithy-md,
# rg and their licenses into ~/.local/share/smithy/versions/<version>/
# ($XDG_DATA_HOME), with ~/.local/bin/smithy ($XDG_BIN_HOME) linking to it; on Windows
# %LOCALAPPDATA%\smithy\versions and %LOCALAPPDATA%\Programs\smithy. It keeps the new version and the
# one it replaces, nothing older (folders not named like a version stay). ~/.smithy keeps data and config. Without gh (or a gh too old for `gh attestation`) nothing
# is installed unless SMITHY_ALLOW_UNATTESTED=1 (checksum only). The skills never download it.
set -eu
repo=Zovaris/smithy
home=${SMITHY_HOME:-$HOME/.smithy}
case ${XDG_DATA_HOME:-} in /*) data=$XDG_DATA_HOME/smithy ;; *) data=$HOME/.local/share/smithy ;; esac
case ${XDG_BIN_HOME:-} in /*) bindir=$XDG_BIN_HOME ;; *) bindir=$HOME/.local/bin ;; esac
limit=${SMITHY_DOWNLOAD_TIMEOUT:-120}
noskills=; version=; role=; yes=; dry=; update=; desktop=; nocli=
for a in "$@"; do
  case $a in
    --update) update=1 ;;
    --no-skills) noskills=1 ;;
    --server) role=server ;;
    --client) role=client ;;
    --both) role=both ;;
    --yes|-y) yes=1 ;;
    --dry-run) dry=1 ;;
    --desktop) desktop=yes ;;
    --no-desktop) desktop=no ;;
    --no-cli) nocli=1; noskills=1; desktop=yes ;;
    *) version=$a ;;
  esac
done
version=${version:-${SMITHY_VERSION:-}}
version=${version#v}

say() { echo "smithy install: $*" >&2; }
die() { say "$*"; exit 3; }
tty=${SMITHY_TTY:-/dev/tty}
ontty() { [ -z "$yes" ] && { [ -n "${SMITHY_TTY:-}" ] || [ -t 2 ]; } && { : < "$tty"; } 2>/dev/null; }

# What to install, asked on a terminal unless a flag already chose: the skills need the CLI (it
# copies them and they run it), the desktop app works alone (it pairs with a server).
if [ -z "$update" ] && [ -z "$desktop" ] && [ -z "$noskills" ] && [ -z "$role" ] && ontty; then
  printf '%s\n' 'smithy install: what do you want to install?' \
    '  1) CLI      the smithy command (also as smt)' \
    '  2) skills   for every coding agent found (installs the CLI too)' \
    '  3) desktop  the desktop app' \
    '  4) all      CLI, skills and desktop app' >&2
  printf 'smithy install: numbers separated by spaces [4] ' >&2
  ans=; read -r ans < "$tty" || true
  case $ans in *4*|all|a) ans='1 2 3' ;; *[123]*) ;; *) ans='1 2 3' ;; esac
  case $ans in *2*) ;; *) noskills=1 ;; esac
  case $ans in *3*) desktop=yes ;; *) desktop=no ;; esac
  case $ans in *1*|*2*) ;; *) nocli=1 ;; esac
fi

# The role: server runs the daemon here as a service (smithy daemon install) and gets the skills;
# client only connects to a server elsewhere (binary only); both, the default, gets the skills and
# lets bare smithy start the daemon when you need it. Asked on a terminal unless a flag says.
if [ -z "$role" ] && [ -z "$update" ] && [ -z "$nocli" ] && ontty; then
  printf 'smithy install: install for [1] server (daemon as a service + skills)  [2] client (connects to a server)  [3] both? [3] ' >&2
  ans=; read -r ans < "$tty" || true
  case $ans in 1|server|s) role=server ;; 2|client|c) role=client ;; *) role=both ;; esac
fi
role=${role:-both}
[ "$role" = client ] && noskills=1

case "$(uname -s)" in
  Darwin) os=darwin ;; Linux) os=linux ;; MINGW*|MSYS*|CYGWIN*) os=windows ;;
  *) die "unsupported OS $(uname -s)" ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;; x86_64|amd64) arch=amd64 ;; *) die "unsupported CPU $(uname -m)" ;;
esac
if [ "$os" = windows ]; then
  lad=${LOCALAPPDATA:-$HOME/AppData/Local}; command -v cygpath >/dev/null 2>&1 && lad=$(cygpath -u "$lad")
  data="$lad/smithy"; bindir="$lad/Programs/smithy"
fi
vdir="$data/versions"
hx=; [ "$os" = windows ] && hx=.exe
exe=smithy$hx
# One archive per platform holds smithy, smithy-md, rg and their licenses (v0.28 on; older releases are refused).
if [ "$os" = windows ]; then asset=smithy-windows-amd64.zip; else asset="smithy-$os-$arch.tar.gz"; fi
# The desktop app's installer for this platform (none for Intel macOS or Linux arm64 yet).
case $os/$arch in
  darwin/arm64) dasset=smithy-desktop-darwin-aarch64.dmg ;;
  linux/amd64) dasset=smithy-desktop-linux-x86_64.AppImage ;;
  windows/amd64) dasset=smithy-desktop-windows-x86_64.setup.exe ;;
  *) dasset= ;;
esac

case $version in ""|*[!0-9A-Za-z.-]*|.*) [ -z "$version" ] || die "bad version: $version" ;; esac

if [ -n "$dry" ]; then
  say "dry run, nothing changes; role $role"
  if [ -n "$nocli" ]; then
    if [ -n "$dasset" ]; then say "would install the desktop app ($dasset) only"; else say "no desktop app build for $os/$arch; nothing to install"; fi
    exit 0
  fi
  say "would download ${version:+v$version}${version:-the latest release} ($asset), check its checksum and attestation, unpack it into $vdir and link $bindir/$exe"
  if [ -n "$noskills" ]; then say "would skip the skills"; else say "would run: smithy skills install"; fi
  [ "$role" = server ] && say "would run: smithy daemon install (the daemon as a service of this user, mode persistent)"
  [ "$role" = client ] && say "would run: smithy config set client.local_daemon off" && say "then point it at your server: smithy servers add <name> <url>"
  if [ "$desktop" = yes ]; then
    if [ -n "$dasset" ]; then say "would install the desktop app ($dasset)"; else say "no desktop app build for $os/$arch; would skip it"; fi
  fi
  exit 0
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/smithy.XXXXXX"); trap 'rm -rf "$tmp"' EXIT

# watch runs a command with a watchdog: after $limit seconds it is killed and watch returns 124.
watch() {
  "$@" & pid=$!
  ( sleep "$limit"; : > "$tmp/timedout"; kill "$pid" ) >/dev/null 2>&1 & dog=$!
  rc=0; wait "$pid" || rc=$?
  kill "$dog" 2>/dev/null || true; wait "$dog" 2>/dev/null || true
  [ -f "$tmp/timedout" ] && { rm -f "$tmp/timedout"; return 124; }
  return $rc
}
fail() { why=$(tr '\n' ' ' < "$tmp/err" 2>/dev/null | sed 's/  */ /g; s/ $//'); die "can't download v$version ($asset): ${why:-unknown error}"; }
fetch() { curl -fsSL --proto "=https" --proto-redir "=https" --connect-timeout 10 --max-time "$limit" "$@"; }
have_gh() { command -v gh >/dev/null 2>&1; }
# get <asset>: downloads one release asset into $tmp; on failure $tmp/err says why.
get() {
  if have_gh; then
    rc=0; watch gh release download "v$version" -R "$repo" -p "$1" -D "$tmp" >/dev/null 2>"$tmp/err" || rc=$?
    [ $rc -eq 124 ] && echo "timed out after ${limit}s" > "$tmp/err"
    return $rc
  fi
  fetch -o "$tmp/$1" "https://github.com/$repo/releases/download/v$version/$1" 2>"$tmp/err"
}
sum() { awk -v a="$1" '$2 == a || $2 == "*"a {print $1}' "$tmp/${2:-checksums.txt}"; }
sha() { (command -v sha256sum >/dev/null 2>&1 && sha256sum "$1" || shasum -a 256 "$1") | awk '{print $1}'; }
attest() { have_gh && gh attestation verify --help >/dev/null 2>&1; }

if [ -z "$version" ]; then
  if have_gh; then version=$(gh release view -R "$repo" --json tagName --jq .tagName 2>/dev/null || true); fi
  [ -n "$version" ] || version=$(fetch -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest" 2>/dev/null | sed 's|.*/tag/||' || true)
  version=${version#v}
  [ -n "$version" ] || die "can't find the latest release; pass a version: sh -s 0.14.1"
fi

# The desktop app is optional: any failure here says why and leaves the CLI installed.
desk() {
  if [ -z "$dasset" ]; then say "no desktop app build for $os/$arch yet; skipped"; return 0; fi
  page="https://github.com/$repo/releases/tag/v$version"
  if ! get desktop-checksums.txt || [ ! -s "$tmp/desktop-checksums.txt" ]; then
    say "v$version has no desktop-checksums.txt, so the app can't be checked; download it from $page"; return 0
  fi
  dwant=$(sum "$dasset" desktop-checksums.txt)
  [ -n "$dwant" ] || { say "v$version ships no $dasset; desktop app skipped"; return 0; }
  say "downloading the desktop app ($dasset)"
  get "$dasset" || { say "can't download $dasset: $(tr '\n' ' ' < "$tmp/err" 2>/dev/null)"; return 0; }
  [ "$dwant" = "$(sha "$tmp/$dasset")" ] || { say "checksum mismatch for $dasset; desktop app not installed"; return 0; }
  if attest; then
    rc=0; watch gh attestation verify "$tmp/$dasset" -R "$repo" >/dev/null 2>&1 || rc=$?
    [ $rc -eq 0 ] || { say "$dasset has no valid build attestation for $repo; desktop app not installed"; return 0; }
  elif [ "${SMITHY_ALLOW_UNATTESTED:-}" != 1 ]; then
    say "can't verify the build attestation of $dasset (no gh); desktop app not installed"; return 0
  fi
  case $os in
    darwin)
      mnt="$tmp/mnt"; mkdir -p "$mnt"
      hdiutil attach -nobrowse -readonly -quiet -mountpoint "$mnt" "$tmp/$dasset" || { say "can't open $dasset; desktop app not installed"; return 0; }
      apps=/Applications; [ -w "$apps" ] || { apps=$HOME/Applications; mkdir -p "$apps"; }
      rc=0; { rm -rf "$apps/smithy.app" && ditto "$mnt/smithy.app" "$apps/smithy.app"; } || rc=$?
      hdiutil detach -quiet "$mnt" || true
      [ $rc -eq 0 ] || { say "can't copy smithy.app to $apps; desktop app not installed"; return 0; }
      # Not notarized: clear the quarantine flag so Gatekeeper opens it without the Open Anyway step.
      xattr -dr com.apple.quarantine "$apps/smithy.app" 2>/dev/null || true
      say "installed the desktop app to $apps/smithy.app" ;;
    linux)
      mkdir -p "$data/desktop" "$bindir"
      { mv -f "$tmp/$dasset" "$data/desktop/smithy-desktop.AppImage" && chmod +x "$data/desktop/smithy-desktop.AppImage" &&
        ln -sfn "$data/desktop/smithy-desktop.AppImage" "$bindir/smithy-desktop"; } || { say "can't install the AppImage; desktop app not installed"; return 0; }
      say "installed the desktop app; open it with: smithy-desktop" ;;
    windows)
      "$tmp/$dasset" /S || { say "the desktop installer failed; run it yourself from $page"; return 0; }
      say "installed the desktop app (Start menu: smithy)" ;;
  esac
}
if [ -n "$nocli" ]; then desk; exit 0; fi

get checksums.txt || fail
[ -s "$tmp/checksums.txt" ] || { echo "release is missing checksums.txt" > "$tmp/err"; fail; }
# Releases before v0.28 ship loose binaries instead of the archive; this installer no longer reads them.
[ -n "$(sum "$asset")" ] || die "v$version is from before v0.28 and has no $asset; this installer needs v0.28 or later. To upgrade from before v0.28, stop at v0.28 first: sh -s 0.28.0, then update"
say "downloading v$version ($asset)"
get "$asset" || fail
[ -s "$tmp/$asset" ] || { echo "release is missing $asset" > "$tmp/err"; fail; }
want=$(sum "$asset")
[ -n "$want" ] && [ "$want" = "$(sha "$tmp/$asset")" ] || die "checksum mismatch for $asset, not installed"
if attest; then
  rc=0; watch gh attestation verify "$tmp/$asset" -R "$repo" >/dev/null 2>&1 || rc=$?
  case $rc in
    0) ;;
    124) die "can't verify the build attestation of $asset: timed out after ${limit}s; not installed" ;;
    *) die "$asset has no valid build attestation for $repo (or gh is offline or signed out: gh auth status), not installed" ;;
  esac
elif [ "${SMITHY_ALLOW_UNATTESTED:-}" = 1 ]; then
  say "build attestation not checked; installing on checksum only (SMITHY_ALLOW_UNATTESTED=1)"
else
  die "can't verify the build attestation of $asset: install or update gh (https://cli.github.com) and sign in, or set SMITHY_ALLOW_UNATTESTED=1 to accept a checksum-only install; not installed"
fi

x="$tmp/x"; mkdir "$x"
if [ "$os" = windows ]; then
  if command -v unzip >/dev/null 2>&1; then unzip -q "$tmp/$asset" -d "$x"; else tar.exe -xf "$(cygpath -w "$tmp/$asset")" -C "$(cygpath -w "$x")"; fi || die "can't unpack $asset, not installed"
else
  tar -xzf "$tmp/$asset" -C "$x" || die "can't unpack $asset, not installed"
fi
[ -f "$x/$exe" ] || die "$asset has no $exe, not installed"
prev=$(readlink "$bindir/$exe" 2>/dev/null || true); prev=${prev%/*}; prev=${prev##*/}
mkdir -p "$vdir/$version" "$bindir"
for f in "$x"/*; do [ -f "$f" ] && mv -f "$f" "$vdir/$version/"; done
chmod +x "$vdir/$version/$exe"
# smt is a short name for smithy.
if [ "$os" = windows ]; then cp -f "$vdir/$version/$exe" "$bindir/$exe"; cp -f "$vdir/$version/$exe" "$bindir/smt$hx"
else ln -sfn "$vdir/$version/$exe" "$bindir/$exe"; ln -sfn "$vdir/$version/$exe" "$bindir/smt"; fi
# Keep the current version and the one it replaces (else the newest other one); drop the rest.
[ -n "$prev" ] && [ "$prev" != "$version" ] && [ -d "$vdir/$prev" ] ||
  prev=$(ls "$vdir" | grep -vxF "$version" | grep -E '^[0-9]+\.[0-9]+' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)
for d in "$vdir"/*/; do
  d=${d%/}; n=${d##*/}
  case $n in [0-9]*.[0-9]*) ;; *) continue ;; esac  # only release versions; a folder of yours stays
  [ "$n" = "$version" ] || [ "$n" = "$prev" ] || rm -rf "$d"
done
# helper <installed name> <label> <fallback>: an optional helper next to smithy (on Windows also
# next to the copy in $bindir, so it is found there); a missing one only says so.
helper() {
  if [ ! -f "$vdir/$version/$1$hx" ]; then say "this release ships no $2 for $os/$arch; $3"; return 0; fi
  chmod +x "$vdir/$version/$1$hx"
  if [ "$os" = windows ]; then cp -f "$vdir/$version/$1$hx" "$bindir/$1$hx"; fi
}
helper rg ripgrep "smithy search --code uses git ls-files or rg on PATH"
helper smithy-md "markdown helper" "the Plans view shows plain markdown"
helper smithy-ai "model helper" "the provider SDKs run in it; without it no model can be reached"
[ -e "$home" ] || { mkdir -p "$home" && : > "$home/.smithy-home"; }  # the marker lets uninstall --purge know the folder is smithy's
say "installed v$version to $vdir/$version/$exe, command $bindir/$exe"
case ":$PATH:" in
  *":$bindir:"*) ;;
  *)
    if [ "$os" = windows ]; then
      say "$bindir is not on PATH; add it to your user PATH (System Properties > Environment Variables)"
    else
      case ${SHELL##*/} in
        zsh) rc=$HOME/.zshrc; line="export PATH=\"$bindir:\$PATH\"" ;;
        bash) rc=$HOME/.bashrc; [ "$os" = darwin ] && rc=$HOME/.bash_profile; line="export PATH=\"$bindir:\$PATH\"" ;;
        fish) rc=${XDG_CONFIG_HOME:-$HOME/.config}/fish/config.fish; line="fish_add_path $bindir" ;;
        *) rc=$HOME/.profile; line="export PATH=\"$bindir:\$PATH\"" ;;
      esac
      say "$bindir is not on PATH; add this line to $rc:"
      echo "  $line" >&2
      if ontty && ! grep -qF "$line" "$rc" 2>/dev/null; then
        printf 'smithy install: add it to %s now? [y/N] ' "$rc" >&2
        ans=; read -r ans < "$tty" || true
        case $ans in
          y|Y|yes)
            mkdir -p "$(dirname "$rc")"
            printf '\n%s\n%s\n' '# smithy: run `smithy` from any terminal' "$line" >> "$rc"
            grep -qxF "$rc" "$home/path-added" 2>/dev/null || echo "$rc" >> "$home/path-added"
            say "added to $rc; open a new terminal" ;;
        esac
      fi
    fi ;;
esac
if [ -n "$noskills" ]; then
  [ "$role" = client ] || say "skills not installed (--no-skills); install them with: $bindir/$exe skills install"
else
  say "installing the skills into every agent found (smithy skills install)"
  "$vdir/$version/$exe" skills install >&2 ||
    say "skills not installed yet (no agent found?); once an agent is installed run: $bindir/$exe skills install"
fi
case $role in
  server)
    say "installing the daemon as a service of this user (smithy daemon install)"
    "$vdir/$version/$exe" daemon install >&2 ||
      say "the service did not install; run it again with: $bindir/$exe daemon install" ;;
  client)
    "$vdir/$version/$exe" config set client.local_daemon off >/dev/null 2>&1 ||
      say "could not set client.local_daemon off; run: $bindir/$exe config set client.local_daemon off"
    say "client only: smithy and the desktop app will not start a daemon here (client.local_daemon off)"
    say "point it at your server with: $bindir/$exe servers add <name> <url>" ;;
  both) [ -n "$update" ] || say "bare smithy starts the daemon when you need it; to keep it always on: $bindir/$exe daemon install" ;;
esac

[ "$desktop" = yes ] && desk
exit 0
