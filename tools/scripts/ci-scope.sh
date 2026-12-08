#!/usr/bin/env bash
set -euo pipefail

go=false web=false skills=false launcher=false
while IFS= read -r -d '' path; do
  case "$path" in
    README.md|CONTRIBUTING.md|AGENTS.md|CLAUDE.md|CHANGELOG.md|docs/*.md|changes/*.md|docs/changelogs/*.md|apps/desktop/*|.github/workflows/apps.yml) ;;
    skills/*.md) skills=true ;;
    apps/web/*) web=true ;;
    internal/web/*|internal/tui/chat/chat_popup.go|tests/web/*)
      go=true web=true ;;
    install.sh|uninstall.sh|tools/launcher/*|tests/shared/*|tools/sync-shared/*|skills/*/scripts/*)
      go=true launcher=true ;;
    cmd/*|internal/*|go.mod|go.sum|.golangci.yml) go=true ;;
    *) go=true web=true skills=true launcher=true ;;
  esac
done
printf 'go=%s\nweb=%s\nskills=%s\nlauncher=%s\n' "$go" "$web" "$skills" "$launcher"
