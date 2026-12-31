---
type: Fault
title: The file system of an output has damage
description: After a crash, the guest can't repair the output disk of a workload or read every file on it.
x-afakt-id: 01mb27cd4jem08btcz8xvww32w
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

# The file system of an output has damage

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

After a crash, the worker starts a small virtual machine without a network to [read the output disk](../architecture/workloads/input-output.md#when-afakt-collects-it). The damage can be too large for a repair.

## Effect

The output is `Failed`, and files can be missing on the server. A file that a program wrote and didn't sync can also be missing without an error. Severity is 4 because people can lose work.

## Cause

The computer or the virtual machine stops while the workload writes. The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design gives the output the reason `OutputDamaged`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the check repair small damage and send the files. With larger damage, it records `OutputDamaged`, and the step has to run again.
