---
type: Fault
title: A build pushes, but can't open its pull
description: The push of a build succeeds, and the forge doesn't open the pull.
x-afakt-id: 01mb28e1gcer3r777y55b6a2a2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: open-pull
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/workflow/agent.go
x-afakt-relations:
  handled-by: [../../../../../systems/work-service.yaml]
---

# A build pushes, but can't open its pull

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | None | 2 | 2 | 4 | Assumed | No |

A [build](../architecture/work-management/workflows/build/index.md) pushes its commit and then opens a pull. The second step can fail.

## Effect

The commit is on the forge without a pull, so nobody reviews it. Severity is 2, because work waits, without loss.

## Cause

The forge doesn't answer, or refuses the call.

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

The plan has the [step](../architecture/work-management/workflows/build/activities.md) try for a limited time, and go on when the forge answers again. It looks for an open pull of the branch before each try.
