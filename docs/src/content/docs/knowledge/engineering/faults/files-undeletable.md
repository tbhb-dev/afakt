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
  - test: "internal/modules/workloads/afaktworker/deletion_internal_test.go#TestDeleteFilesLeft"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmprovider/delete_internal_test.go#TestDeleteLeavesFiles"
    shows: stand-in
  - test: "internal/modules/workloads/internal/cli/afakt/workload/delete/delete_test.go#TestRun"
    shows: stand-in
  - test: "internal/modules/workloads/afaktworker/deletion_internal_test.go#TestDeleteRemovedWorker"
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
  - file: internal/app/agent/run.go
    names: [conclude]
  - file: internal/modules/workloads/internal/adapters/vmprovider/delete.go
    names: [Delete, filesLeft]
  - file: internal/modules/workloads/internal/domain/workload_deletion.go
    names: [ConfirmDeletion, Abandon]
  - file: internal/modules/workloads/internal/cli/afakt/workload/delete/delete.go
    names: [await]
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
- **`afakt-next workload delete` and `run --rm`:** the worker removes the files, and the server has what it couldn't remove. `delete` returns 1 with `workload stopped, but not all its files were deleted`, the folder or file that's still there, the reason, and the command that tries again. `run --rm` warns with the same message and keeps the command's exit status. The workload stays `Terminating` in `view`, and `list` shows it. The worker's log has `workload files not deleted`, the workload, the folder and the reason, also when `run` has ended before.
- **Later:** `list` warns `local workload folder not listed`, with the folder and `it has no boot record`. If someone locked the folder itself, its boot record stays, and `list` still shows the workload. After `run --rm`, the next `run` or agent launch then warns `abandoned workload not removed`.

A second case is a server's workload whose worker someone removed before that worker confirmed the removal of the files. `delete` then returns 1, and `run --rm` warns. The message has the IDs of the workload and the worker:

```text
delete workload "ID": worker ID was removed before it said that the files are gone, so they may still be on its computer
```

`view` shows the workload as `Terminated`. afakt can't tell whether the files are there.

## Handling

### What afakt does

It stops the workload and deletes what it can. Then it reports the rest, without another try. The supervisor's log goes after the other files, and the folder last. The log stays as long as any other file does, and `delete` still finds the workload by its ID.

For a workload of the server, the worker first renames its folder to `.deleted-` and the folder's name. Lists of workloads skip such a folder, so other work goes on beside what's left. afakt removes the supervisor's log after that folder. Until somebody asks again, the server keeps the workload `Terminating` with what's left. For a removed worker, it has the workload as `Terminated` and keeps which worker never answered.

### What to do

Each of these steps deletes the workload's disks, and you can't undo that.

- **After `delete` or `run --rm`:** correct the cause, such as the lock on a file in Finder. Then run the `delete` command from the message, or the same `delete` again if there's none. In the first second after the failure, it can say `no such local workload`. Run it again then.
- **After `afakt-next workload delete` or `run --rm`:** correct the cause on the worker's computer, such as the permission of a folder. Then run `afakt-next workload delete ID` again.
- **After a removed worker:** another `delete` can't help. afakt has no command that removes the files on that computer. The workload's folder is in the folder `workloads` of the worker's data folder.
- **After an agent run:** on the worker's host, run `afakt workload delete --local ID` with the `workloadID` from the result. If that fails, its error has the reason. Correct the cause, and run it again.
- **After a `run --rm` that ended first:** if `list` still shows the workload, correct the cause. Then delete it by its ID. If `list` only warns about the folder, afakt no longer has the ID, so remove the folder by hand. First, look in `~/Library/Logs/dev.afakt/` for the log with the folder's name and `.log`. If it has `workload files not deleted`, correct the cause, and remove the folder and that log. If not, the folder can hold [someone's work](workload-record-damaged.md).

### Not built yet

Nobody has decided how a person learns about files that stay when `run --rm` ends first, or how `delete` could remove them without an ID.
