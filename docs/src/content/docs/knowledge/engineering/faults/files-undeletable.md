---
type: Fault
title: afakt can't delete a workload's files
description: macOS refuses to remove a file in the folder of a workload that someone deletes.
x-afakt-id: 01mafnd2y0e8ktn110cd43b0fw
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: delete
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 1
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestDeleteLockedDisk"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestDeleteReportsFilesLeft"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestRemoveReportsFilesLeft"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestKillReportsFilesLeft"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedDeletionKeepsLog"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartReportsLeftovers"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [removeFiles]
  - file: internal/adapter/outbound/vmprovider/stop.go
    names: [Kill, filesLeft]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [watch, removeLocal]
---

# afakt can't delete a workload's files

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 1 | 1 | 1 | Reproduced | Stand in |

After the workload stops, `delete` or `run --rm` removes its folder. macOS can refuse, such as when someone locked a file in Finder.

## Effect

The workload's disks stay on the Mac, with everything that was in them. Someone who deleted the workload for privacy has to delete them again. The folder is open only to the same user, so severity is 1.

## Cause

A locked file, or changed permissions. That's unusual in this folder, so probability is 1, a guess. Reproduced at `6e268ab7`, plus the handling below, on a real virtual machine. Its disk file had a lock, for `delete` and for `run --rm`.

## Prevention

None.

## Detection

`delete` returns 1, and `run --rm` returns 125 in place of the command's status. Both print `workload stopped, but not all its files were deleted`. The folder that's still there follows, then the reason, such as `operation not permitted`, and the command that deletes the rest. For a `lost` workload, `delete` prints only the reason. `list` warns about the folder. If `run --rm` ends before its workload does, only the supervisor's log has the error, after `workload files not deleted`. After a second Ctrl-C, `run --rm` prints the same error but returns 2.

## Handling

### What afakt does

It stops the workload and deletes what it can. Then it reports the rest, without another try. It deletes the supervisor's log after the other files, and the folder last. While any other file stays, someone can read the reason in the log, and `delete` finds the workload until nothing remains.

### What to do

Correct the cause, such as the lock on a file in Finder. Then run the `delete` command from the message. In the first second after the failure, it can say that there's no such workload. Run it again then.

### Not built yet

Nobody has decided how a person learns about files that stay when `run --rm` ends first.
