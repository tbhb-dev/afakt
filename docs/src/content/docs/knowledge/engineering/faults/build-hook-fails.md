---
type: Fault
title: A hook of the repository fails in a build
description: A pre-commit or pre-push hook fails or changes a file. The build pushes nothing from that attempt.
x-afakt-id: 01mb28e1eef5nsrnfj5jxp5f5y
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: run-hooks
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

# A hook of the repository fails in a build

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | None | 2 | 2 | 4 | Assumed | No |

Before the push, a build runs the [repository's hooks](../architecture/workloads/snapshots.md#the-build-workflow) in a workload of their own. A hook can fail or change a file.

## Effect

The maker gets the output as its next message, and the next attempt starts. Severity is 2, because work gets much slower, or stops until a person looks, without loss.

## Cause

The maker's work doesn't pass the hook, or the hook needs something that the workload doesn't have, such as a tool or the network.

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

The plan has the maker go on with the same files and session. Nobody has decided on a time limit for a hook that hangs, or on a limit for failed attempts end the build.
