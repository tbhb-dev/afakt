---
type: Fault
title: A main process's output stream breaks
description: The one stream with the output of a main process closes before the exit code has arrived.
x-afakt-id: 01mahxmpxbfrhvmbef3av5z7cg
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestTaskFails"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/attach_test.go#TestMainExit"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestCommands"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestPausedGuest"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/run-command.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [open, end]
  - file: internal/adapter/supervisor/attach.go
    names: [Attach]
---

# A main process's output stream breaks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Run command](../../../../../systems/run-command.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

`run` gets the output of its main process through one stream, from the start of the process to its exit code. That stream can close before its end, while the workload still runs.

## Effect

The rest of the output is gone, and `run` returns 125 without the exit code. The supervisor sees that `run` has ended, and [stops the main process](run-client-disconnects.md), although it could have gone on. With `--rm`, it also deletes the workload and its files. Severity is 4 because someone loses running work.

## Cause

- **The guest can't store some of the output,** for example because [its disk is full](system-disk-full.md). It then ends the stream without an exit code.
- **The guest pauses for more than a minute** right after it has started the process, and before it has opened the stream.
- **The workload ends.** That's [a fault of its own](workload-ends-during-command.md).

A stream has no time limit, and a slow reader doesn't break it. Probability is 3, as for [a full system disk](system-disk-full.md#cause), and how often it happens to `run` is a guess. At `2d340b6f4`, a full disk in a real workload broke the stream of `exec`, which works the same way. Stand-in tests cause that and the late guest, also with `exec`.

## Prevention

The process starts only when `run` is there to read the output, so it can't print anything before that.

## Detection

`run` returns 125. If the guest gave up the output, the error says `the workload lost the command's exit status, and maybe some of its output: its system disk may be full, and the command may still be running`. If the stream ended for another reason, such as a guest that opened it too late, it says `the connection to the guest was lost, and the command may still be running`.

## Handling

### What afakt does

If the connection seems lost, `run` waits up to 1 second for the reason, in case the workload has ended. It doesn't connect again, because the supervisor lets only one client attach to a main process, once. The supervisor still records the exit code of the process if it learns it. `list` shows that, unless `--rm` has deleted the workload.

### What to do

Wait until `afakt workload list --local` shows the workload as `exited` or `lost`, or doesn't show it anymore. That can take 40 seconds. The exit status can come from the supervisor's stop, so it doesn't show whether the command worked.

If the workload is still there, [copy the files](main-process-ends-first.md#what-to-do) that you need. Check what the command did before you repeat it.

### Not built yet

The plan has logs on the host. A client could then continue where its stream broke.
