---
type: Fault
title: A workload's folders are unavailable
description: afakt can't create or prepare the local workload's folders or open a required file.
x-afakt-id: 01mahxmpxbfgxbdgc1dzh5tjd2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [prepare, provider, create]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [Launch, spawn]
  - file: internal/adapter/outbound/vmprovider/socket.go
    names: [bind]
  - file: internal/support/files/files_unix.go
    names: [OwnedDir]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [files-undeletable.md]
---

# A workload's folders are unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Read in code | No |

afakt can't read or write a folder or file it needs to start a local workload.

## Effect

The workload can't start. Severity is 2 because a person needs to correct the local storage settings.

## Cause

A file is in place of a folder, afakt lacks write permission on a folder, or the storage is unavailable. Probability is 2, a guess. Read in code for `run`.

## Prevention

afakt checks the control socket path and makes its folders private before preparing disks.

## Detection

`run` reports the underlying file or folder error and returns status 125. The folder for the control sockets is an exception. If that's the problem, the error says `stopped while booting: the image may lack a tool, or check`, followed by the path of `workspace.ext4`. That's in the folder with the virtual machines' files, which is the wrong one. That part comes from reading the code. When it has printed an ID already, the ID alone doesn't mean the workload started.

## Handling

### What afakt does

It aborts the launch. A failure after afakt creates a workload folder can leave partial files if cleanup also fails.

### What to do

Check the selected local folders, their permissions, and available space. Check also the folder `afakt` in the one that `getconf DARWIN_USER_TEMP_DIR` prints. It has to belong to you and have mode `0700`. Correct the cause and try again. Use `list --local` to check whether a partial workload remains.

### Not built yet

Nobody has decided how to report a failure to remove leftover files from a failed start.
