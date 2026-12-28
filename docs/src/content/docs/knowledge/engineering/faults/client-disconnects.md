---
type: Fault
title: A running command loses its connection
description: The terminal closes, or afakt fails or is killed, and the command keeps running in the workload.
x-afakt-id: 01mafncqg5ffavp5d88ppb62v8
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/supervise_test.go#TestKilledClient"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestInterruptedStart"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestInterruptedStartSilent"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestClientLeaves"
    shows: stand-in
  - test: "internal/guest/runtime/signals_linux_test.go#TestSignalGroup"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/shell_test.go#TestShellLeave"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/shell_test.go#TestShellLosesTerminal"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [command-input-cut.md]
x-afakt-code:
  - file: internal/app/workload/service.go
    names: [Exec]
  - file: internal/app/workload/exec.go
    names: [begin, interrupt]
  - file: internal/app/workload/shell.go
    names: [copyInput, killUnreachable]
  - file: internal/app/workload/leave.go
    names: [keyWatch]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [Start, abandon]
  - file: internal/guest/runtime/tasks_linux.go
    names: [Exec, Signal]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [watchHangup]
---

# A running command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 4 | 16, critical | Reproduced | Stand in |

A terminal closes, or `afakt` ends for another reason, after the guest has answered the request from `exec` or `shell`. The command keeps running in the workload. That's on purpose, but afakt has no way back to it. If the client leaves [before the answer arrives](guest-stops-answering.md#what-afakt-does), the supervisor queues a cancel notice for a sent `exec`. The main process of a [disconnected run](run-client-disconnects.md) stops instead.

## Effect

Whoever started the command can't see the rest of its output or its exit status. It keeps using CPU and memory, and it can keep changing files. Someone who runs it again has two copies working on the same files. The guest discards its output. Severity is 4 because people lose the command's result. To get it, someone has to end the command and run it again.

## Cause

- **The terminal closes, or something kills `afakt` outright.** `exec` passes on only Ctrl-C and `SIGTERM`. `shell` ends its shell after a `SIGTERM` or the keys Ctrl-P and Ctrl-Q, but not after the terminal closes.
- **The output has nowhere to go.** In `exec ID -- COMMAND | head`, `head` ends first, and then `afakt` ends on its next write. The same happens when the Mac's disk is full, as in `exec ID -- COMMAND > file`.
- **Ctrl-C on a command that started programs in the background.** A shell makes a program that it starts with `&` ignore the interrupt, and signals don't go to one that starts with `setsid`. If the command itself ends, both keep running.
- **Ctrl-P and then Ctrl-Q in a `shell` of a workload that doesn't answer.** `shell` returns, and the shell stays.
- **An interrupt while the command starts, right when the guest stops answering.** `exec` and `shell` can return before the command starts or stops. The supervisor can still have a cancel notice queued. The client can also stop waiting when two signals arrive within a millisecond, because the second one ends `afakt` before it has sent `SIGKILL`.

Probability is 4 because people close terminals all the time. Reproduced with the real guest code, and at `00763aa28` with real workloads for `| head`, a full disk, and Ctrl-C. At `df35f5555`, an interrupt during the start left a command in real workloads. Either the supervisor didn't answer, or two signals came at once. A command has no time limit: with simulated time, one that had been quiet for 70 minutes still passed on 4 MiB of input and output.

## Prevention

`exec` passes on Ctrl-C and `SIGTERM`, and kills the command if it doesn't end within 3 seconds. The programs that the command started get these signals too, unless they started with `setsid`. If the signal arrives while the command is starting, `exec` and `shell` end it before they return. They wait up to 1 second for that.

In a `shell`, Ctrl-P and then Ctrl-Q end it too. That needs an answer from the workload within half a second. Without one, the shell stays. Either way, other programs that the shell started can stay.

## Detection

Little. If the terminal or the output pipe closed, or something killed `afakt`, there's no message. Otherwise, it depends on what happened:

- **Ctrl-C or `SIGTERM` during `exec`:** it returns 2. If the workload doesn't confirm that the command ended, it says `the command may still be running in the workload`. If it says `the command in the workload ended` or `killed the command in the workload`, programs that the command started can still run.
- **`SIGTERM`, or Ctrl-P and Ctrl-Q, during `shell`:** it returns 2 with the first or the last of these messages.
- **An interrupt during the start:** `exec` and `shell` return 2 with `stopped waiting: the command may have run in the workload`. As a rule, they've ended the command by then.
- **Output that `exec` can't write,** such as when the Mac's disk is full: it returns 1 with `write the command's output` and the reason. It doesn't say that the command still runs. With the same message, [`run`](run-client-disconnects.md) returns 125, and its supervisor stops the main process.

## Handling

### What afakt does

The supervisor notices within a second that the client has gone, and gives up the command's streams. The command keeps running.

### What to do

Find the process with `afakt workload exec --local ID -- ps -ef`. A plain `ps` can leave out a shell. Ending a program loses what it hasn't saved. End it with `afakt workload exec --local ID -- kill PID`, and do the same with the programs that it started. A shell from `shell` can ignore that, so use `kill -HUP PID` for it. If a program stays, use `kill -KILL PID`.

For long work, write the output and the status to files in `/workspace`, and read them with another `exec`:

```sh
afakt workload exec --local "$id" -- sh -c 'make > /workspace/log 2>&1; echo $? > /workspace/status'
```

Before you start a command again, check with `ps -ef` that the first one and its programs have ended.

### Not built yet

The plan has a way to list the commands in a workload and to stop one.
