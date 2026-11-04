---
name: deploy
description: Deploy the application with pre-flight checks, confirmation, and post-deploy verification.
argument-hint: [staging|production]
disable-model-invocation: true
allowed-tools: Bash(git status *) Bash(git diff *) Bash(git log *) Bash(git branch *)
---

Deploy target: $ARGUMENTS (default: staging). Commands come from the "Команды" section of CLAUDE.md. If a needed command is TODO, stop and ask me for it.

## 1. Pre-flight
- `git status`: working tree must be clean; if not, stop and show what is dirty.
- Show current branch and `git log` since the last deploy/tag (short). For production the branch must be main/release; otherwise stop.
- Run lint, typecheck, build.
- Run the FULL test suite once, with `CLAUDE_FULL_TESTS=1` prefixed to the command. Show only failures.
Any failure: stop, report, do not deploy.

## 2. Confirm
Summarize: target, branch, commit SHA, what changed, migrations (if any), rollback method.
For production, ask for explicit confirmation with AskUserQuestion (Deploy / Cancel). For staging, proceed unless something looks risky.

## 3. Deploy
Run the deploy command for the target from CLAUDE.md. Do not push, tag, or apply infra changes by any other route. Never use force flags.

## 4. Verify
Run the health check from CLAUDE.md; check that the new version is live (version endpoint, logs, or status command). Report result in 3-5 lines.

## 5. On failure
Do not roll back automatically. Report what failed, current state, and the rollback command; ask me before running it.
