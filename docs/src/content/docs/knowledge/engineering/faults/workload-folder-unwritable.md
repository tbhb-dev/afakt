---
type: Fault
title: A workload's folders are unavailable
description: afakt can't create or prepare the local workload's folders or open a required file.
x-afakt-id: 01mahxmpxbfgxbdgc1dzh5tjd2
x-afakt-fault-status: approved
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
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestEarlyRefusals"
    shows: stand-in
x-afakt-code:
  - file: internal/app/workload/start.go
    names: [create]
  - file: internal/adapter/outbound/vmprovider/local/boot.go
    names: [storage]
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [Open]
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

## Prevention

afakt checks the length of the control socket path before preparing disks. On Linux, a fresh home without `XDG_RUNTIME_DIR` can use the state folder for control sockets. The supervisor creates missing parents with mode `0700` before binding.

## Detection

`create` returns status 1, and `run` returns 125. The error has the path and the system's own reason, such as `permission denied`, `operation not permitted`, or `not a directory`. If locking a file fails, for example on a file system that can't lock files, the error has no path, only “lock:” and the system's reason, such as `lock: operation not supported` or `lock: no locks available`. The supervisor checks the folder for the control sockets. If that's the problem, the error starts with `the workload ended`, and has the path of the supervisor's log. For a wrong owner or mode, it says `must belong to you and have mode 0700`. When it has printed an ID already, the ID alone doesn't mean the workload started.

## Handling

### What afakt does

It aborts the launch and removes the new workload's folder. It never removes a folder that another process uses. If files stay, the error has the folder, the reason, and the command that deletes the rest.

### What to do

Check the selected local folders, their permissions, and available space. Check the control socket folder too. On macOS, look for `afakt` under the folder that `getconf DARWIN_USER_TEMP_DIR` prints. On Linux, look in `$XDG_RUNTIME_DIR/afakt`. Without a runtime directory, it's `$XDG_STATE_HOME/afakt/run`, or `~/.local/state/afakt/run` if that variable isn't set either. The socket directories must belong to you and have mode `0700`. Correct the cause and try again. Use `list --local` to check whether a partial workload remains.

### Not built yet

Nobody has decided what afakt should do on a file system that can't lock files. Today, the new folder stays with an empty `owner` file, because afakt can't tell whether another process uses it. `list` warns about it, and a person has to remove it by hand.
