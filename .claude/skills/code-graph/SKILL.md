---
name: code-graph
description: Navigate a large codebase cheaply with a symbol map and usage lookup. Use before reading many files, or for "where is X defined", "who uses X", "what depends on Y".
argument-hint: [symbol or question]
---

Goal: answer structural questions without reading whole files.

1. Symbol map: run `${CLAUDE_PROJECT_DIR}/.claude/scripts/repo-map.sh` (rebuilds `.claude/cache/repo-map.txt` only if the repo changed). Then grep the map for names, e.g. `rg -n "UserService" .claude/cache/repo-map.txt`.
2. Usages / dependents: `${CLAUDE_PROJECT_DIR}/.claude/scripts/who-uses.sh <symbol>` lists files and counts that reference the symbol, plus import lines.
3. If LSP tools or a code-graph MCP server are available in this session, prefer them for definitions, references, and call hierarchy; fall back to the scripts above.
4. Read only the needed ranges (offset/limit). For broad exploration delegate to the Explore subagent.

Question: $ARGUMENTS

Answer with `path:line` references and a short dependency summary. Say clearly when the map may be stale or incomplete (dynamic imports, reflection, generated code).
