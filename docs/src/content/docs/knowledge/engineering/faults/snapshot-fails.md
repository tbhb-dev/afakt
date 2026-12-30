---
type: Fault
title: A snapshot fails or disappears with its worker
description: A worker can't copy the disks of a workload, or disappears before the server has the copy.
x-afakt-id: 01mb27cd6nf4pr92xet8jx9jbz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: snapshot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks.go
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
---

# A snapshot fails or disappears with its worker

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 2 | 2 | 4 | Assumed | No |

A [snapshot](../architecture/workloads/snapshots.md#taking-one) is a copy of the disks of a workload. The copy can fail, or the worker can disappear before the upload ends.

## Effect

The steps that need the snapshot fail. The workload itself goes on. Severity is 2, because a person or a workflow can take a new snapshot, as long as the source is still there.

## Cause

- The guest is in the middle of a turn, so the answer is `StillRunning`.
- The copy of the disks fails.
- The worker disappears before the server has the snapshot.

The probability is a guess.

## Prevention

After a [freeze](../architecture/workloads/snapshots.md#the-freeze), the guest reports whether the freeze of its file systems lasted the whole time. If it didn't, the worker throws the copy away and tries again.

## Detection

None, because nothing can report it yet. The design has the phases `Failed`, with a reason, and `Lost`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the guest go on without a copy if the worker can't make one. The workflow that needs a lost snapshot says what to repeat. If a `delete --snapshot` fails, the workload stays.
