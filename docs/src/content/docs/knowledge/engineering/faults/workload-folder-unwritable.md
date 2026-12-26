---
type: Fault
title: A workload's folders are unavailable
description: afakt can't create or prepare the local workload's folders or open a required file.
x-afakt-id: 01mahxmpxbfgxbdgc1dzh5tjd2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T15:03:32Z"
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedFirstWrite"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartReportsLeftovers"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestCreateReportsFilesLeft"
    shows: stand-in
  - test: "internal/driver/windows/hcs/disk_windows_test.go#TestMakeDisksTaken"
    shows: stand-in
x-afakt-code:
  - file: internal/driver/windows/hcs/disk_windows.go
    names: [makeDisks]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [prepare, provider, create]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [Launch, start, spawn]
  - file: internal/adapter/outbound/vmprovider/socket.go
    names: [bind]
  - file: internal/driver/macos/files/private_darwin.go
    names: [MakePrivate, OwnedDir, CheckOwnedDir]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [files-undeletable.md]
---

# A workload's folders are unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

afakt can't read or write a folder or file it needs to start a local workload.

## Effect

The workload can't start. Severity is 2 because a person needs to correct the local storage settings.

## Cause

A file is in place of a folder, afakt lacks write permission on a folder, or the storage is unavailable. Probability is 2, a guess. Read in code for `run`.

The driver for Windows also makes each disk's file in the workload's folder. It fails when a file has that name already, when a writable disk is on another volume, or when the folder's disk is full. It then removes the files that it made. No command starts this driver yet, and this part comes from reading the code.

## Prevention

afakt checks the control socket path and makes its folders private before preparing disks.

## Detection

`run` returns status 125. Its error has the path and the system's own reason, such as `permission denied`, `operation not permitted`, or `not a directory`. The supervisor checks the folder for the control sockets. If that's the problem, the error starts with `the workload ended`, and has the path of the supervisor's log. For a wrong owner or mode, it says `must belong to you and have mode 0700`. When it has printed an ID already, the ID alone doesn't mean the workload started.

## Handling

### What afakt does

It aborts the launch and removes the new workload's folder. It never removes a folder that another process uses. If files stay, the error has the folder, the reason, and the command that deletes the rest.

### What to do

Check the selected local folders, their permissions, and available space. Check also the folder `afakt` in the one that `getconf DARWIN_USER_TEMP_DIR` prints. It has to belong to you and have mode `0700`. Correct the cause and try again. Use `list --local` to check whether a partial workload remains.

### Not built yet

If the file system can't lock files, the new folder stays with an empty `owner` file, because afakt can't tell whether another process uses it. `list` warns about it, and a person has to remove it by hand.
