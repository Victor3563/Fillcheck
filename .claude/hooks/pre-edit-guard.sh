#!/usr/bin/env bash
# PreToolUse(Edit|Write|MultiEdit): block edits to files that must not be changed by hand.
# Exit 2 blocks the tool call and shows the reason to Claude.
set -uo pipefail

command -v jq >/dev/null || exit 0

input=$(cat)
file=$(jq -r '.tool_input.file_path // empty' <<<"$input")
old=$(jq -r '.tool_input.old_string // empty' <<<"$input")
new=$(jq -r '.tool_input.new_string // empty' <<<"$input")
[[ -n "$file" ]] || exit 0
rel=$(realpath -m --relative-to="${CLAUDE_PROJECT_DIR:-.}" "$file")

block() {
  echo "blocked edit of $rel: $1" >&2
  exit 2
}

case "$rel" in
  docs/requirements/*)
    block "requirements are agreed team documents; record the mismatch under 'Открытые вопросы' in docs/ROADMAP.md and ask the user" ;;
  go.sum)
    block "go.sum is generated; run go mod tidy" ;;
  *.golden)
    block "golden files are regenerated with 'go test ./<pkg> -update' and reviewed by diff" ;;
  docs/adr/0*.md)
    is_supersede_status_edit=false
    [[ "$old" == Статус:* && "$new" == "Статус: заменён ADR-"* && "$new" != *$'\n'* ]] && is_supersede_status_edit=true
    if [[ -f "$file" ]] && grep -q '^Статус: принято' "$file" && [[ "$is_supersede_status_edit" == false ]]; then
      block "accepted ADRs are immutable (ADR-0001); write a new ADR, then edit only the old one's status line to 'Статус: заменён ADR-NNNN · date'"
    fi ;;
  .env|*/.env|*.pem|*.key)
    block "secrets are never edited by Claude" ;;
esac
exit 0
