#!/usr/bin/env bash
# SessionStart: put the current roadmap stage and working tree state into Claude's context.
set -uo pipefail

cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0

if [[ -f docs/ROADMAP.md ]]; then
  echo "=== docs/ROADMAP.md: current stage ==="
  awk '/^## Текущий этап/{on=1} on&&/^## /&&!/^## Текущий этап/{exit} on' docs/ROADMAP.md
  echo
  echo "=== open questions ==="
  awk '/^## Открытые вопросы/{on=1;next} on&&/^## /{exit} on' docs/ROADMAP.md
fi

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "=== git ==="
  git log --oneline -5 2>/dev/null
  git status --short 2>/dev/null | head -20
fi

echo
echo "Reminder: plan-work before multi-file tasks; go-style/go-testing before code; self-review before done."
exit 0
