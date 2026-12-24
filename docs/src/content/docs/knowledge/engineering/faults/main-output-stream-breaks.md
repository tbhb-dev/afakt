---
type: Fault
title: A main process's output stream breaks
description: A stream closes before the main process has sent its exit event.
x-afakt-id: 01mahxmpxbfrhvmbef3av5z7cg
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T06:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: retry
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestFollowRedials"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/run_test.go#TestReplayOffset"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestFollow"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [follow, awaitExit]
  - file: internal/adapter/outbound/vmprovider/output.go
    names: [readOutput]
---

# A main process's output stream breaks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Retry | 1 | 2 | 2 | Reproduced | Stand in |

A stream of main process output can close while the workload still runs.

## Effect

Output is delayed until replay resumes. Severity is 1 while the next stream works. Loss of the workload itself has [a separate outcome](workload-ends-during-command.md).

## Cause

A stream expires after one hour, or a connection ends during a frame. Probability is 2, a guess for an unexpected break. Stand-in tests end a stream after an output frame and check the next requested offset and the final status. The code sets a one-hour deadline.

## Prevention

Each event has an offset. The guest keeps the event log and the client advances its offset after copying an event.

## Detection

The client recognizes a read failure as a stream that ended too soon. In most cases, a person sees only a delay.

## Handling

### What afakt does

The client waits one second and calls the guest again from its next offset. The supervisor also resumes its own follower. If opening a new stream fails, the client tries again every second for as long as the supervisor runs. The supervisor keeps trying while the session is open.

### What to do

Wait for output to continue. While `run` waits, `list` shows whether the workload still runs. If `run` returns an error, check the state of the workload before repeating the command.

### Not built yet

The plan has bounded logs and reports when the guest discards output before a client can read it.
