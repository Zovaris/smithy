#!/usr/bin/env bash
set -euo pipefail

for sha in "$@"; do
  runs=$(gh api --paginate "repos/$GITHUB_REPOSITORY/actions/workflows/check.yml/runs?head_sha=$sha&status=success" \
    --jq '.workflow_runs[].id')
  while IFS= read -r run; do
    [[ -n $run ]] || continue
    passed=$(gh api --paginate "repos/$GITHUB_REPOSITORY/actions/runs/$run/jobs" \
      --jq '.jobs[] | select(.conclusion == "success") | .name')
    if grep -Fxq check <<< "$passed" && grep -Fxq go <<< "$passed"; then
      echo "Validated $sha in check run $run"
      exit 0
    fi
  done <<< "$runs"
done

echo 'No successful Go validation and check gate for the tag or release PR' >&2
exit 1
