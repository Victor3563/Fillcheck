#!/usr/bin/env bash
# Stop: when Go code changed in the working tree, run make check before Claude may finish.
# Exit 2 sends the failures back to Claude, which then continues working.
set -uo pipefail

input=$(cat)
if command -v jq >/dev/null && [[ "$(jq -r '.stop_hook_active // false' <<<"$input")" == "true" ]]; then
  exit 0
fi

cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || exit 0

changed=$(git status --porcelain -- '*.go' go.mod go.sum .golangci.yml 2>/dev/null)
[[ -n "$changed" ]] || exit 0

if ! out=$(make check 2>&1); then
  {
    echo "make check failed. Fix the cause before finishing (do not disable checks):"
    tail -n 60 <<<"$out"
  } >&2
  exit 2
fi
exit 0
