#!/usr/bin/env bash
# PostToolUse(Edit|Write|MultiEdit): format the edited Go file, then vet its package
# and run commentguard on it. Exit 2 feeds the problems back to Claude.
set -uo pipefail

command -v jq >/dev/null || { echo "post-edit-go: jq not installed, skipping" >&2; exit 0; }

file=$(jq -r '.tool_input.file_path // empty')
[[ "$file" == *.go && -f "$file" ]] || exit 0

cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
problems=""

if ! out=$(golangci-lint fmt "$file" 2>&1); then
  problems+="format failed (file probably does not compile):\n$out\n"
fi

if ! out=$(go run ./tools/commentguard "$file" 2>&1); then
  problems+="$out\n"
fi

pkg_dir=$(dirname "$file")
if ! out=$(go vet "./$(realpath --relative-to=. "$pkg_dir")" 2>&1); then
  problems+="go vet:\n$out\n"
fi

if [[ -n "$problems" ]]; then
  printf "%b" "$problems" >&2
  exit 2
fi
exit 0
