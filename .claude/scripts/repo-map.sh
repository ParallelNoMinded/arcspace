#!/usr/bin/env bash
# Build a compact symbol map: one line per file, symbols as name:line.
# Output: .claude/cache/repo-map.txt (rebuilt only when HEAD/worktree changed).
# Uses universal-ctags if installed, otherwise just lists files.
set -uo pipefail
cd "${CLAUDE_PROJECT_DIR:-.}"
out=".claude/cache/repo-map.txt"
stamp=".claude/cache/repo-map.stamp"
mkdir -p .claude/cache

if git rev-parse --git-dir >/dev/null 2>&1; then
  key="$(git rev-parse HEAD 2>/dev/null)-$(git status --porcelain 2>/dev/null | md5sum | cut -c1-8)"
  files=$(git ls-files)
else
  key="nogit-$(date +%Y%m%d%H)"
  files=$(find . -type f -not -path './.git/*' -not -path '*/node_modules/*' -not -path './.venv/*' | sed 's#^\./##')
fi

if [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$key" ] && [ -f "$out" ]; then
  echo "repo map up to date: $out ($(wc -l < "$out") lines)"; exit 0
fi

if command -v ctags >/dev/null 2>&1 && ctags --version 2>&1 | grep -qi 'universal'; then
  printf '%s\n' "$files" | ctags -L - -f - --fields=+n --excmd=number 2>/dev/null \
    | awk -F'\t' '!/^!_/ {
        line=""; for(i=4;i<=NF;i++) if($i ~ /^line:/){line=substr($i,6)}
        if(line=="") next
        syms[$2]=syms[$2] " " $1 ":" line
      }
      END { for(f in syms) print f ":" syms[f] }' | sort | head -n 5000 > "$out"
else
  printf '%s\n' "$files" > "$out"
  echo "note: universal-ctags not found, map contains file list only" >&2
fi
echo "$key" > "$stamp"
echo "repo map written: $out ($(wc -l < "$out") lines)"
