---
type: Fault
title: A running command loses its connection
description: The terminal closes, or afakt fails or is killed, and the command keeps running in the workload.
x-afakt-id: 01mafncqg5ffavp5d88ppb62v8
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: cannot-stop
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [system-disk-full.md, command-input-cut.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [Exec]
  - file: internal/bootstrap/localworkload/exec.go
    names: [interrupt]
  - file: internal/guest/runtime/tasks_linux.go
    names: [Exec, Signal]
  - file: internal/guest/rpc/session.go
    names: [callLimit, operationTimeout, serveStream]
---

# A running command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 4 | 8, critical | Reproduced | No |

A terminal closes, or `afakt` ends for another reason, while a command from `exec` or `shell` is running. The command keeps running in the workload. That's on purpose, but afakt has no way back to it. The main process of a [disconnected run](run-client-disconnects.md) stops instead.

## Effect

Whoever started the command can't see the rest of its output or its exit status. It keeps using CPU and memory, and it can keep changing files. Someone who runs it again has two copies working on the same files. Its output still [fills the system disk](system-disk-full.md). Severity is 2 because someone has to find and end it.

## Cause

- **The terminal closes, or something kills `afakt` outright.** `exec` passes on only Ctrl-C and `SIGTERM`. `shell` kills its shell after a `SIGTERM`, but not after the terminal closes.
- **The output has nowhere to go.** In `exec ID -- COMMAND | head`, `head` ends first, and then `afakt` ends on its next write. The same happens when the Mac's disk is full, as in `exec ID -- COMMAND > file`.
- **Ctrl-C on a command that started others.** The signal goes to the first process only.
- **The command prints a lot after an hour.** The guest gives each call one hour. After that, the output goes on only for as long as `afakt` keeps up with it. Otherwise the guest closes the connection. `run` connects again, but `exec` and `shell` don't.

Probability is 4 because people close terminals all the time. Reproduced with the real guest code, and at `00763aa28` with real workloads for `| head`, a full disk, and Ctrl-C. A command that printed a line every 10 seconds still gave its whole output and its status after 67 minutes. That a lot of output ends the connection comes from reading the code.

## Prevention

`exec` passes on Ctrl-C and `SIGTERM`, and kills the command if it doesn't end within 3 seconds.

## Detection

Little. When the Mac's disk is full, `exec` returns 1 with `no space left on device`. When the guest closes the connection, it returns 1 with `the output stream ended early`. Both errors leave out that the command still runs. After Ctrl-C, `exec` says so. If something killed `afakt`, there's no message.

## Handling

### What afakt does

Nothing. The command keeps running.

### What to do

Run `afakt workload exec --local ID -- ps` to find the process, then end it the same way with `kill`. For long work, write the output and the status to files in `/workspace`, and read them with another `exec`:

```sh
afakt workload exec --local "$id" -- sh -c 'make > /workspace/log 2>&1; echo $? > /workspace/status'
```

Before you start a command again, check with `ps` that the first one has ended.

### Not built yet

The plan has a way to list the commands in a workload and to stop one.

The commands still run [an older guest](../architecture/workloads/vm-images.md#in-the-first-iteration), and this page describes that one. In the guest on `main`, a command that nobody reads from keeps running too. Its output takes at most 16 MiB of the system disk, and goes away when it ends.
