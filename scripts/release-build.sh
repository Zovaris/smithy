#!/bin/sh
# Builds the release assets into <out> (default dist): per platform one archive,
# smithy-<os>-<arch>.tar.gz (smithy-windows-amd64.zip on Windows), holding smithy, smithy-md, rg,
# LICENSE and ripgrep-LICENSE.txt; then smithy-skills.tar.gz and checksums.txt.
# Usage: scripts/release-build.sh <version> [out]. SMITHY_TARGETS limits the platforms (local runs).
# The release workflow runs it on the tag; run it locally to see the asset set.
set -eu
version=${1:?usage: release-build.sh <version> [out]}
out=${2:-dist}
targets=${SMITHY_TARGETS:-darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64}
root=$(cd "$(dirname "$0")/.." && pwd -P)
stage=$(mktemp -d "${TMPDIR:-/tmp}/smithy-release.XXXXXX"); trap 'rm -rf "$stage"' EXIT
mkdir -p "$out"; out=$(cd "$out" && pwd -P)
gnutar=; tar --version 2>/dev/null | grep -q GNU && gnutar=1
pack() { # pack <archive.tar.gz> <dir> <files...>
  a=$1; d=$2; shift 2
  if [ -n "$gnutar" ]; then tar -czf "$a" -C "$d" --owner=0 --group=0 --numeric-owner "$@"; else tar -czf "$a" -C "$d" --uid 0 --gid 0 "$@"; fi
}

SMITHY_TARGETS=$targets sh "$root/scripts/fetch-ripgrep.sh" "$stage"
for t in $targets; do
  os=${t%/*}; arch=${t#*/}; x=; [ "$os" = windows ] && x=.exe
  d="$stage/$os-$arch"; mkdir -p "$d"
  (cd "$root" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -tags harness,grpcnotrace -trimpath -ldflags "-s -w -X main.version=$version" -o "$d/smithy$x" ./cmd/smithy)
  (cd "$root" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$d/smithy-md$x" ./cmd/smithy-md)
  cp "$root/LICENSE" "$d/LICENSE"; cp "$stage/ripgrep-LICENSE.txt" "$d/ripgrep-LICENSE.txt"
  files="smithy$x smithy-md$x rg$x LICENSE ripgrep-LICENSE.txt"
  if [ "$os" = windows ]; then
    # shellcheck disable=SC2086
    (cd "$d" && zip -q -9 -X "$out/smithy-$os-$arch.zip" $files)
  else
    # shellcheck disable=SC2086
    pack "$out/smithy-$os-$arch.tar.gz" "$d" $files
  fi
  # Transition, delete in v0.29: the loose assets v0.27's install.sh downloads (smithy-<os>-<arch>.gz
  # and smithy-rg-<os>-<arch>.gz; raw .exe on Windows), so an older install.sh still installs this
  # release. v0.27 never fetches smithy-md, so it gets no loose copy.
  if [ "$os" = windows ]; then
    cp "$d/smithy.exe" "$out/smithy-$os-$arch.exe"; cp "$d/rg.exe" "$out/smithy-rg-$os-$arch.exe"
  else
    gzip -9 -c "$d/smithy" > "$out/smithy-$os-$arch.gz"; gzip -9 -c "$d/rg" > "$out/smithy-rg-$os-$arch.gz"
  fi
  cp "$stage/ripgrep-LICENSE.txt" "$out/ripgrep-LICENSE.txt"
  # End of the transition block.
done
pack "$out/smithy-skills.tar.gz" "$root/skills" hush ledger refine scout simple smelt tend use-smithy warden
rm -f "$out/checksums.txt"
(cd "$out" && for f in *; do [ -f "$f" ] || continue
  echo "$( (command -v sha256sum >/dev/null 2>&1 && sha256sum "$f" || shasum -a 256 "$f") | awk '{print $1}')  $f"
done) > "$stage/checksums.txt"
mv "$stage/checksums.txt" "$out/checksums.txt"
ls -la "$out"
