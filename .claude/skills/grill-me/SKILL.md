---
name: grill-me
description: Interview the user relentlessly about a plan or idea until requirements and risks are clear, before any code is written.
argument-hint: [plan or idea]
disable-model-invocation: true
---

Grill me on this plan or idea: $ARGUMENTS

If no argument was given, use the plan we've been discussing.

Rules:
1. Before asking anything, check whether the codebase can answer it (read code, configs, docs). Only ask what only I can answer.
2. Ask ONE question at a time (use AskUserQuestion, 2-4 options). Mark your recommended option first with "(Recommended)" and say in a line why.
3. Walk the decision tree in order, going deeper where I'm unsure or contradict myself:
   - goal and success metric; who is the user
   - scope: what is explicitly out
   - constraints: deadlines, stack, compatibility, budget
   - data model and interfaces
   - failure modes, edge cases, security, performance
   - testing strategy (cheapest check that proves it works)
   - rollout, migration, rollback
4. Challenge weak answers directly. Point out conflicts with earlier answers.
5. Stop when remaining questions would not change the plan (usually 5-12 questions).

Do NOT write or edit code in this skill.

Finish with:
- Decision log: question, my answer, in a compact list.
- Open risks and assumptions.
- Proposed implementation plan: ordered steps, files likely touched, how each step is verified.
Then ask: go / adjust / stop.
