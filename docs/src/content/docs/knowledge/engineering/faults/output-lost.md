---
type: Fault
title: A worker loses an output before the server has it
description: The disk with an output is gone or unreadable, or a person ends the workload by force, before the upload ends.
x-afakt-id: 01mb27cd4yfvmsfaxmytwt3anr
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: collect-output
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/app/workload/content/output.go
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
---

# A worker loses an output before the server has it

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

The worker keeps the [output disk](../architecture/workloads/input-output.md#when-afakt-collects-it) until the server confirms that it has the files. The disk can go away before that.

## Effect

Nobody can get the files back. Severity is 4 because people can lose work.

## Cause

- The disk is gone, or nobody can read it.
- A person ends the workload by force while its worker doesn't answer.
- A person removes the worker by force.

The probability is a guess.

## Prevention

The worker keeps the disk and tries again while it can't reach the server. A delete of the workload waits for the confirmation, unless a person forces it.

## Detection

None, because nothing can report it yet. The design gives the output the reason `OutputLost`. A silent worker alone doesn't set it, because the worker can come back.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan records `OutputLost`. The step has to run again.
