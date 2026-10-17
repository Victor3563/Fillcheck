#!/usr/bin/env bash
# PreToolUse(Bash): block shell commands that bypass project checks or destroy history.
set -uo pipefail

command -v jq >/dev/null || exit 0
cmd=$(jq -r '.tool_input.command // empty')
[[ -n "$cmd" ]] || exit 0

block() {
  echo "blocked command: $1" >&2
  exit 2
}

[[ "$cmd" =~ --no-verify ]] && block "--no-verify skips git hooks; fix the failing check instead"
[[ "$cmd" =~ git[[:space:]]+push.*(--force|-f([[:space:]]|$)) ]] && block "force push rewrites shared history; ask the user"
[[ "$cmd" =~ git[[:space:]]+reset[[:space:]]+--hard ]] && block "git reset --hard discards work; ask the user"
[[ "$cmd" =~ git[[:space:]]+clean[[:space:]]+-[a-zA-Z]*f ]] && block "git clean -f deletes untracked files; ask the user"
[[ "$cmd" =~ core\.hooksPath ]] && [[ ! "$cmd" =~ core\.hooksPath[[:space:]]+\.githooks ]] && block "git hooks path is fixed to .githooks"
[[ "$cmd" =~ golangci-lint.*(--disable|--no-config|-D[[:space:]]) ]] && block "do not disable linters to pass checks; fix the code or add a justified //nolint"
[[ "$cmd" =~ (^|[[:space:];&|])rm[[:space:]]+-[a-zA-Z]*r[a-zA-Z]*[[:space:]]+(/|~|\.|\*)([[:space:]]|$) ]] && block "recursive delete of a root, home or project directory"
exit 0
