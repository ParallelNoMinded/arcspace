# Project Rules

Permanent rules for the ArcSpace project. This skill is auto-loaded at the start of every session.

## Responsibilities

0. **Git workflow (mandatory)** — NEVER push directly to `main`/`master`. GitLab protects `main` (push = No one, merge = Maintainers), and the local pre-push hook (`scripts/git-hooks/pre-push`) blocks it too. All changes go through: feature branch (`no-jira-<short>` or `jira-<KEY>-<short>`) → commit (prefix `[NO JIRA]`/`[JIRA-<KEY>]`, description in Russian) → push branch → Merge Request to `main` → merge (only with user's explicit permission).

1. **CHANGELOG** — before completing any task, ensure `docs/CHANGELOG.md` is updated.
   - Format: [Keep a Changelog](https://keepachangelog.com/)
   - Sections: `Added`, `Changed`, `Fixed`, `Removed`, `Infrastructure`, `Moved`
   - Each entry must reference relevant ADR numbers if applicable.
   - Do NOT update the changelog for trivial/refactoring-only changes; use judgment.

2. **Architecture Decision Records (ADR)** — when introducing a notable architectural/technical decision:
   - Create a new ADR in `docs/adr/NNN-title.md` (file number = ADR number, header `# ADR-NNN: …`)
   - Use the template: Title, Status, Date, Author, Context, Decision, Consequences, Files Affected
   - Update the index table in `docs/adr/README.md`
   - ADR numbering: increment from the highest existing number

3. **README.md index** — keep `docs/adr/README.md` in sync (add new row for each ADR).

4. **Sync before start (mandatory)** — at the beginning of every work session, BEFORE reading code or planning: `git fetch origin` and check whether local `main`/working branch diverged from `origin/main` (new commits, merged MRs, colleagues' branches). If the working base moved, rebase the plan on fresh `origin/main`: re-verify assumptions that depend on repo state (who changed what, what is already merged/deployed). Never diagnose production behavior against stale local code.

## What counts as a "notable architectural decision"

- New dependency, library, or service
- Change in data model or schema
- Change in API contract or protocol
- Component decomposition or restructuring
- Infrastructure/tooling choice (CI/CD, deployment, observability)
- Security or compliance approach
- Performance or scalability strategy

## What does NOT need an ADR

- Bug fixes
- Cosmetic UI changes
- Refactoring without behavioral change
- Dependency updates (patch/minor)
- Test additions

## Triggering

This skill is passive — it does not generate prompts. It defines rules that the agent must follow in every session.
