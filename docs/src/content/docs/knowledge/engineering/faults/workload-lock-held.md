---
type: Fault
title: A process holds the lock of a workload without a supervisor
description: delete keeps a workload whose supervisor is gone for as long as another process holds its lock.
x-afakt-id: 01maytcj30fvjthc2ws15chjwd
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T17:20:00Z"
x-afakt-fault-step: delete
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestHeldLock"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestDiscard"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [Delete, stop]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, DiscardLost]
---

# A process holds the lock of a workload without a supervisor

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

The folder of each local workload has a lock file, `owner`. The workload's supervisor holds its lock for as long as it runs. If another process holds it after the supervisor is gone, `delete` doesn't remove the workload.

## Effect

The workload's folder and disks stay, and take up disk space until the other process lets go. The disks keep their data. Only a running supervisor needs the boot files, such as the kernel, so afakt may delete those. Severity is 1, for a leftover.

## Cause

Another `afakt` command holds the lock for a moment while it looks at a workload. It can hold it for longer in these cases, which come from reading the code:

- Someone suspends a command at that moment, such as with Ctrl-Z.
- Another `delete` of the same workload still removes large files, or someone suspended it.

A program that isn't part of afakt can lock the file too.

Reproduced at `0b39c537c` on Linux with the built `afakt`, in temporary folders. For the trial, a script made the workload's folder, and `flock` locked the file `owner` in it. One run used a shared lock, and the other an exclusive one. Nobody has seen it in use, so probability is a guess.

## Prevention

None. A lock ends with the processes that hold it, so a crash doesn't leave it behind.

## Detection

`afakt workload delete --local ID` exits with status 1. The error depends on the kind of lock:

- **A shared lock,** which lets other commands read the workload: ``a process holds its lock, so nothing was deleted: wait a moment and run the command again``. `list` shows the workload as `lost`, or as `exited` if the supervisor saved its exit status.
- **An exclusive lock:** ``its supervisor holds its lock and didn't stop, so its folder is kept``. afakt takes the other process for the supervisor, although there's none. Without a saved exit status, `list` shows the workload as `running`, and `exec` says that it's still booting. In the trial, the error ended with ``end the supervisor: workload stopped``.

A supervisor that's still there can cause the second error too. Then see [A workload's supervisor stops answering](supervisor-hangs.md).

## Handling

### What afakt does

It keeps the folder and the disks, and says so. With a shared lock, it first tries for a moment to get the lock for itself. In the second case, it also tries to end the supervisor that the folder records, and finds none.

### What to do

1. Wait a moment and run `delete` again.
2. If it fails again, find the workload's folder. `afakt workload view --local ID` shows it after `Folder`.
3. Run `lsof "FOLDER/owner"`, where `FOLDER` is that folder. It lists the processes that have the file open. On Linux, `lslocks` also shows the kind of lock: `READ` for a shared one, and `WRITE` for an exclusive one.
4. Look at it with `ps -o pid,stat,command -p PID`.
   - **A `T` in the `STAT` column** means that it's suspended. Continue it with `fg` in its terminal, or with `kill -CONT PID`.
   - **Another `delete`** may still be removing files, so wait.
   - **`afakt-workload`** is a supervisor. [Follow its page](supervisor-hangs.md#what-to-do).
5. If it still holds the lock, first save what you need from the workload's folder. The next steps remove its files, and you can't undo that. `kill PID` ends the process, along with its other work. Then run `delete` again.

Don't delete the file `owner` to get around the lock. `delete` then removes the workload at once, although the other process still has the old file locked. The trial showed that.

The trial on Linux ran `lsof` and `lslocks` on the file. Nobody has tried these steps on a Mac.

### Not built yet

Nobody has decided whether the error should show which process holds the lock. Nobody has decided either what it should say instead of “its supervisor” when there's no supervisor.
