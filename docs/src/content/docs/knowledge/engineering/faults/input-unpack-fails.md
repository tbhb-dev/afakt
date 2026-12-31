---
type: Fault
title: The guest can't unpack an input
description: The guest refuses an input archive, so the workload doesn't start.
x-afakt-id: 01mb27cd58fam9tpdyz4tj9swb
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: create
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/guest/runtime/start_linux.go
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
---

# The guest can't unpack an input

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | None | 2 | 2 | 4 | Assumed | No |

Before the first container starts, the guest writes the [input](../architecture/workloads/input-output.md#input) of a workload to its input disk. It accepts only regular files and folders below the target.

## Effect

The workload doesn't start, so nobody loses work. Severity is 2, because a person has to give another input.

## Cause

The archive has a link or a device. afakt's own guest leaves those out when it makes an archive, so this takes a faulty or hostile source. The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. In the design, the instance fails with `InputInvalid`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the instance fail with `InputInvalid`. The host never unpacks the archive itself.
