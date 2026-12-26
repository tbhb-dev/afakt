---
type: Fault
title: A main process's output stream breaks
description: The one stream with the output of a main process closes before the exit code has arrived.
x-afakt-id: 01mahxmpxbfrhvmbef3av5z7cg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestTaskFails"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/attach_test.go#TestMainExit"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/attach_test.go#TestAttach"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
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
| [afakt](../../../../../systems/afakt.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

`run` gets the output of its main process through one stream, from the start of the process to its exit code. That stream can close before its end, while the workload still runs.

## Effect

The rest of the output is gone, and `run` returns 125 without the exit code. The supervisor sees that `run` has ended, and [stops the main process](run-client-disconnects.md). Severity is 3 because someone has to run the command again.

## Cause

- **The guest can't store some of the output,** for example because [its disk is full](system-disk-full.md). It then ends the stream without an exit code.
- **The guest pauses for more than a minute** right after it has started the process, and before it has opened the stream.
- **The workload ends.** That's [a fault of its own](workload-ends-during-command.md).

A slow reader can hold the stream open while the main process runs. Once the supervisor hears that the process ended, it gives the reader up to 10 seconds to receive the remaining output and status before it starts shutting down the virtual machine. Probability is 2, a guess. Stand-in tests end a stream without an exit code.

## Prevention

The process starts only when `run` is there to read the output, so its beginning always arrives.

## Detection

`run` returns 125. If the guest gave up the output, the error says `the workload lost the command's exit status, and maybe some of its output: its system disk may be full, and the command may still be running`. If the stream ended for another reason, such as a lost guest connection, it says `the connection to the guest was lost, and the command may still be running`.

## Handling

### What afakt does

`run` waits up to 1 second for the reason, in case the workload has ended. It doesn't connect again, because the guest doesn't keep output that it has sent. The supervisor still records the exit code of the process if it learns it, and `list` shows that.

### What to do

Check the state of the workload with `list` before you repeat the command.

### Not built yet

The plan has logs on the host. A client could then continue where its stream broke.
