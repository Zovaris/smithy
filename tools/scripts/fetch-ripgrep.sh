#!/bin/sh
# Downloads ripgrep for every release target (or those in SMITHY_TARGETS, e.g. "darwin/arm64"),
# checks each archive against the sha256 pinned below and writes <out>/<os>-<arch>/rg(.exe) plus
# <out>/ripgrep-LICENSE.txt (ripgrep is MIT or Unlicense). tools/scripts/release-build.sh runs it; bump
# version and sums together.
set -eu
version=16.0.0
out=${1:-stage}
base=https://github.com/BurntSushi/ripgrep/releases/download/$version
tmp=$(mktemp -d "${TMPDIR:-/tmp}/rg.XXXXXX"); trap 'rm -rf "$tmp"' EXIT
mkdir -p "$out"
while read -r target triple ext sum; do
  os=${target%/*}; arch=${target#*/}
  case " ${SMITHY_TARGETS:-$target} " in *" $target "*) ;; *) continue ;; esac
  name=ripgrep-$version-$triple
  curl -fsSL --proto "=https" --retry 3 -o "$tmp/$name.$ext" "$base/$name.$ext"
  got=$( (command -v sha256sum >/dev/null 2>&1 && sha256sum "$tmp/$name.$ext" || shasum -a 256 "$tmp/$name.$ext") | awk '{print $1}')
  [ "$got" = "$sum" ] || { echo "fetch-ripgrep: checksum mismatch for $name.$ext" >&2; exit 1; }
  case $ext in
    zip) unzip -q -o "$tmp/$name.$ext" -d "$tmp" ;;
    *) tar -xzf "$tmp/$name.$ext" -C "$tmp" ;;
  esac
  x=; [ "$os" = windows ] && x=.exe
  mkdir -p "$out/$os-$arch"; cp "$tmp/$name/rg$x" "$out/$os-$arch/rg$x"
  # ripgrep 14.1.1's macOS builds linked Homebrew's libpcre2 and failed on Macs without it.
  if LC_ALL=C grep -a -q -e /opt/homebrew/ -e /usr/local/opt/ "$out/$os-$arch/rg$x"; then
    echo "fetch-ripgrep: $name links a Homebrew library; it would not run on a Mac without it" >&2; exit 1
  fi
  if [ ! -f "$out/ripgrep-LICENSE.txt" ]; then
    { echo "ripgrep $version, https://github.com/BurntSushi/ripgrep, dual-licensed MIT or Unlicense."
      echo; cat "$tmp/$name/LICENSE-MIT"; echo; cat "$tmp/$name/UNLICENSE"; } > "$out/ripgrep-LICENSE.txt"
  fi
done <<'TARGETS'
darwin/arm64 aarch64-apple-darwin tar.gz 5a145656d5067144001bfce6648767fd3254599aa736f1ffdb7fb907760b8ca1
darwin/amd64 x86_64-apple-darwin tar.gz aa9183b0e0bfac03c5818895ad18b75001c402d230063898abfe5a58cd413caa
linux/arm64 aarch64-unknown-linux-gnu tar.gz 0b0bddcfaf42be1f3c56bf929d70defd1a2d96f2577aecbd7029a3734ddb4740
linux/amd64 x86_64-unknown-linux-musl tar.gz 54268ab4643c00a290a29b0086066d64b3f56236dd805ec64629a86f9bd29fd0
windows/amd64 x86_64-pc-windows-msvc zip f418ae83e63046a94a7b5f3a44bf3a169f66e689164856ecee02547131c73931
TARGETS
