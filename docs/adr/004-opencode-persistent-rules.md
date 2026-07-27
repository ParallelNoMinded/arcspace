# ADR-004: OpenCode persistent rules for changelog and ADR

**Status:** Accepted
**Date:** 2026-07-17
**Author:** ArcSpace Team

## Context

The ArcSpace project uses OpenCode as its AI coding assistant. OpenCode supports
a skill system (`.opencode/skills/`) that provides structured instructions to the
agent at session start.

Previously, there were no persistent rules requiring the agent to:

- Update `docs/CHANGELOG.md` when making changes
- Create Architecture Decision Records (ADR) for architectural decisions
- Maintain the ADR index in `docs/adr/README.md`

As a result, the agent would sometimes complete tasks without recording what
changed or why — relying solely on the conversation history, which is lost
between sessions.

The project already had a `decision-log` skill available in the system prompt
that knows the ADR format, but it was not registered in `opencode.json`.

## Decision

1. **Create a new skill** `.opencode/skills/project-rules/SKILL.md` that defines:
   - Mandatory CHANGELOG updates before task completion
   - Mandatory ADR creation for architectural decisions
   - Clear criteria for what constitutes an architectural decision vs. routine work
   - ADR index maintenance requirement

2. **Register two skills** in `opencode.json`:
   - `project-rules/**` — the new rules above
   - `decision-log/**` — existing skill that knows ADR format and conventions

3. **Create ADR index** `docs/adr/README.md` — a table linking all ADR files with
   number, title, status, and date.

4. **Do NOT use `CLAUDE.md`** — OpenCode does not read this file. The skill system
   is the correct mechanism for persistent agent instructions.

## Consequences

- Every session, the agent loads `project-rules` and `decision-log` skills and
  follows the CHANGELOG and ADR rules automatically.
- No more forgotten changelog entries or undocumented architectural decisions.
- The `project-rules` skill is passive (no prompt generation) — it only defines
  constraints; the agent must still exercise judgment.
- Future project-specific rules can be added to the same skill file.
- ADR-004 itself documents the meta-decision of adopting this workflow.

## Files Affected

- `.opencode/skills/project-rules/SKILL.md` — new skill (created)
- `opencode.json` — added `project-rules/**` and `decision-log/**` to skills.allow
- `docs/adr/README.md` — new ADR index (created)
- `docs/adr/004-opencode-persistent-rules.md` — this file (created)
