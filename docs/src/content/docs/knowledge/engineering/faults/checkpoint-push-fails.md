---
type: Fault
title: A checkpoint can't push its work
description: The Git server refuses or misses the push of a workload's work, so the only copy is on the workload's disk.
x-afakt-id: 01makd7zn5073bcnfbthhyqy54
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T06:54:00Z"
x-afakt-fault-step: push
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/checkpoint_test.go#TestCheckpointKeepsUnpushedWork"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/app/workload/exec.go
    names: [Checkpoint]
  - file: internal/app/workload/lease.go
    names: [finish, keeps]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [Shutdown]
---

# A checkpoint can't push its work

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A checkpoint pushes the work in a workload to a branch, and then ends the workload. The push can fail.

## Effect

The work isn't on the branch. The only copy is on the workload's disk. Severity is 3, because a person has to get it from there.

## Cause

The Git server is away or refuses the push, or the workload expires or crashes before the push ends. Reproduced at `6e268ab7` with a stand-in guest and a stand-in Git server. Probability is 2, a guess. No afakt command makes a checkpoint yet.

## Prevention

None.

## Detection

The checkpoint returns the error of the push and the path of the disk.

## Handling

### What afakt does

It shuts the workload down and keeps its folder. It deletes the folder only after a push that worked, and also after the archive if the caller asked for one. A revoked workload is the exception: afakt deletes its folder even during a push.

afakt doesn't push again. The next start of the server logs `workload not adopted: its disks are kept`, with the folder.

### What to do

Copy the disk from the path in the error. It's a Linux disk image that macOS can't open by itself, so use a Linux computer. When the work is safe, delete the workload's folder.

### Not built yet

Nobody has decided whether afakt should try the push again, or how to reach the files on a kept disk through afakt.
