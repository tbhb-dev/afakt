---
type: Fault
title: Somebody else's pull has the branch name of a build
description: The search for the pull of a build finds a pull from somebody else with the same branch name.
x-afakt-id: 01mb28e1h2e64849skfg6gehgc
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: open-pull
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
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

# Somebody else's pull has the branch name of a build

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | None | 3 | 2 | 6, critical | Assumed | No |

A build looks for an open pull of its source branch before each try. It can [find one from somebody else](../architecture/work-management/workflows/build/faults.md#faults).

## Effect

A stranger's code could count as the agent's. Severity is 3, because a person has to look at that pull, and the work needs one more run.

## Cause

Somebody opens a pull from a fork, or from another account, with the same branch name.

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

The plan has the build accept a pull only from afakt's own account and the same repository.
