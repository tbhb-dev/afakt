---
type: Fault
title: The host with the newest disks doesn't come back
description: A worker that alone has the newest disks of a workload never comes back.
x-afakt-id: 01mb27cd5kf5p8v2mawm68cw2m
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/records/lost.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# The host with the newest disks doesn't come back

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

For a while, [only one worker has the newest disks](../architecture/workloads/instances.md#crashes) of a workload. That computer can break or disappear.

## Effect

Only the last stored copy is left. A long turn can lose hours of work in files, while the transcript is on the server already. Severity is 4 because people lose work.

## Cause

The computer breaks, somebody takes it away, or somebody deletes its data. The probability is a guess.

## Prevention

The server gets a copy of the disks some time after a conversation goes idle, and at the end of an instance. Work since the last copy has no protection.

## Detection

None, because nothing can report it yet. The design shows the condition `WorkerReachable` as false. A computer that's off for a while looks the same as one that never comes back.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has everything wait while the worker is silent, so that no disk gets a second writer. A person then removes the worker with `afakt worker remove`, which needs `--force` while it still has workloads. The instance becomes `Lost`, and the workload `Blocked`. That person either continues from the stored copy or deletes the workload. Nobody has designed the command that continues it.
