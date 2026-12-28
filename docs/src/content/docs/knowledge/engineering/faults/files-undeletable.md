---
type: Fault
title: afakt can't delete a workload's files
description: macOS refuses to remove a file in the folder of a workload that someone deletes.
x-afakt-id: 01mafnd2y0e8ktn110cd43b0fw
x-afakt-fault-status: approved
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
  - file: internal/app/workload/agent.go
    names: [conclude]
---

# afakt can't delete a workload's files

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 1 | 1 | 1 | Reproduced | Stand in |

After the workload stops, `delete` or `run --rm` removes its folder. A worker does the same after an agent run. macOS can refuse, such as when someone locked a file in Finder.

## Effect

The workload's disks stay on the Mac, with everything that was in them. Someone who deleted the workload for privacy has to delete them again. The folder is open only to the same user, so severity is 1.

## Cause

A locked file, or changed permissions. That's unusual in this folder, so probability is 1, a guess. Reproduced at `6e268ab7`, plus the handling below, on a real virtual machine. Its disk file had a lock, for `delete` and for `run --rm`.

## Prevention

None.

## Detection

- **`delete` and `run --rm`:** `delete` returns 1. `run --rm` returns 125 in place of the command's status, or 2 after a second Ctrl-C. Both print `workload stopped, but not all its files were deleted`. The folder that's still there follows, then the reason, such as `operation not permitted`, and the command that deletes the rest. For a `lost` workload, `delete` prints only the reason.
- **A `run --rm` that ends before its workload:** no command reports it. The supervisor's log has `workload files not deleted`, the folder, and the reason.
- **An agent run on a worker:** the result is `failed` with the reason `workload-not-removed`, even if the agent succeeded. It can also mean that the workload didn't stop.
- **Later:** `list` warns `local workload folder not listed`, with the folder and `it has no boot record`. If someone locked the folder itself, its boot record stays, and `list` still shows the workload. After `run --rm`, the next `run` or agent launch then warns `abandoned workload not removed`.

## Handling

### What afakt does

It stops the workload and deletes what it can. Then it reports the rest, without another try. It deletes the supervisor's log after the other files, and the folder last. It keeps the log while any other file is left, and `delete` still finds the workload by its ID.

### What to do

Each of these steps deletes the workload's disks, and you can't undo that.

- **After `delete` or `run --rm`:** correct the cause, such as the lock on a file in Finder. Then run the `delete` command from the message, or the same `delete` again if there's none. In the first second after the failure, it can say `no such local workload`. Run it again then.
- **After an agent run:** on the worker's computer, run `afakt workload delete --local ID` with the `workload_id` from the result. If that fails, its error has the reason. Correct the cause, and run it again.
- **After a `run --rm` that ended first:** if `list` still shows the workload, correct the cause. Then delete it by its ID. If `list` only warns about the folder, afakt no longer has the ID, so remove the folder by hand. First, look in `~/Library/Logs/dev.afakt/` for the log with the folder's name and `.log`. If it has `workload files not deleted`, correct the cause, and remove the folder and that log. If not, the folder can hold [someone's work](workload-record-damaged.md).

### Not built yet

Nobody has decided how a person learns about files that stay when `run --rm` ends first, or how `delete` could remove them without an ID.
