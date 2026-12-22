---
type: Fault
title: afakt can't delete a workload's files
description: macOS refuses to remove a file in the workload's folder, and delete says nothing about it.
x-afakt-id: 01mafnd2y0e8ktn110cd43b0fw
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: delete
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 2
x-afakt-fault-occurrence: 2
x-afakt-fault-detection: 5
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: low
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [release]
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [watch]
---

# afakt can't delete a workload's files

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Low | 2 | 2 | 5 | Reproduced | No |

After the workload stops, `delete` removes its folder. macOS can refuse, such as when someone locked a file in Finder.

## Effect

The workload's disks stay on the Mac, with everything that was in them. Someone who deleted the workload for privacy believes that the files don't exist anymore. The folder is open only to the same user, so severity is 2.

## Cause

A locked file, or changed permissions. That's unusual in this folder, so occurrence is 2, a guess. Reproduced on an earlier commit by locking the disk file of a stand-in workload. The code hasn't changed.

## Prevention

None.

## Detection

None for a workload that was running, because `delete` returns 0. For a lost one, `delete` reports the problem.

## Handling

### What afakt does

Nothing. It doesn't try again.

### What to do

To check, run `delete` once more. If the folder is still there, it either removes it or says why it can't.

### Not built yet

Nobody has decided whether `delete` should fail and show the folder that it couldn't remove.
