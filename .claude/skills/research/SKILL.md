---
name: research
description: Researches a technical question (libraries, APIs, approaches, versions) on the web and in the repo, and returns a sourced summary.
argument-hint: <question>
context: fork
agent: researcher
background: false
---

Research this question: $ARGUMENTS

Plan:
1. Identify what is already pinned/used in the repo (package.json, lockfiles, pyproject, existing code) relevant to the question.
2. Run 3-8 focused searches; open primary sources (official docs, changelogs, source repos). Verify versions and dates.
3. If options exist, compare at most 3 on: fit with the current stack, maturity/maintenance, cost/complexity, risks.

Return in the format from your instructions: answer, findings with confidence, recommendation for this project, sources.
