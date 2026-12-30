---
type: Fault
title: afakt can't restore the saved memory of a workload
description: A suspended instance can't resume from its saved memory. The next instance starts from its disks.
x-afakt-id: 01mb27cd6afer98vngjmtz55qx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
---

# afakt can't restore the saved memory of a workload

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 2 | 2 | 4 | Assumed | No |

A suspended conversation has its memory in an encrypted file on one worker. The worker can fail to [resume from it](../architecture/workloads/instances.md#idle-conversations).

## Effect

The files stay, but the processes and the volumes in memory are gone. If the worker has no free slot, the next message also waits until the server has the disks. Severity is 2, because an agent can do the lost steps again.

## Cause

- The restore fails, for example because the file doesn't match its digest.
- The hypervisor or the processor of the worker changed.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design ends the instance as `Succeeded` with the reason `Idle`, as when saved memory expires.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan deletes the saved memory and its key. It stores the frozen disks, and the next instance starts from them.
