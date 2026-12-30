---
type: Fault
title: The source branch moves during a build
description: Somebody else pushes to the source branch while a build works. The build pushes nothing.
x-afakt-id: 01mb28e1f1ewb8pp6ak1a2t2k1
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: push-commit
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/workflow/agent.go
x-afakt-relations:
  handled-by: [../../../../../systems/work-service.yaml]
---

# The source branch moves during a build

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | None | 3 | 2 | 6, critical | Assumed | No |

A [build](../architecture/work-management/workflows/build/index.md) starts from one commit. Before the push, somebody else changes the source branch.

## Effect

The build ends as `Outdated`, without sending its commit to the forge. Severity is 3, because the work needs one more run.

## Cause

A person or another tool pushes to the branch of the pull.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the pull workflow look at the new head.
