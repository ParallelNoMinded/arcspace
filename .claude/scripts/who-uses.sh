#!/usr/bin/env bash
# Usage: who-uses.sh <symbol>
# Lists files referencing a symbol (with counts) and import-like lines.
set -uo pipefail
sym="${1:?usage: who-uses.sh <symbol>}"
cd "${CLAUDE_PROJECT_DIR:-.}"

if command -v rg >/dev/null 2>&1; then
  echo "== files referencing '$sym' (count) =="
  rg -w --count-matches --no-heading -g '!node_modules' -g '!.git' -g '!dist' -g '!build' -g '!.claude/cache' "$sym" . | sort -t: -k2 -nr | head -n 30
  echo
  echo "== import/require lines =="
  rg -w -n --no-heading -g '!node_modules' -g '!.git' -g '!dist' -g '!build' -g '!.claude/cache' \
    -e "^\s*(import|from|require|use|using|include)\b.*\b${sym}\b" . | head -n 30
else
  echo "== files referencing '$sym' =="
  grep -rlw --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=dist --exclude-dir=build "$sym" . | head -n 30
fi
