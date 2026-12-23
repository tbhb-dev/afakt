---
type: Fault
title: A workload runs out of guest calls
description: The guest has too many calls in progress and can't accept another one.
x-afakt-id: 01mahxmpxbe6cantknbgz2h3dv
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-23T17:02:06Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [Serve, slotsPerPeer]
  - file: internal/adapter/outbound/vmprovider/run_darwin.go
    names: [Follow]
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [abandon]
  - file: internal/adapter/outbound/vmprovider/guest_darwin.go
    names: [Signal]
---

# A workload runs out of guest calls

| Area | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | 2 | 2 | 4 | Read in code | No |

The guest has 16 simultaneous call slots. Following the main process from both the supervisor and `run` uses two of them.

## Effect

New commands, output replay, and signal delivery can fail. A caller may lose its connection to a running command. Severity is 2 because someone must wait for calls to end or stop the workload.

## Cause

Sixteen concurrent calls, including ones that keep waiting after their clients leave, fill every slot. Probability is 2, a guess. The original stand-in reproduction used `exec` calls. Reading the code shows that `run` makes its own follow and signal calls too. No current test exercises this combination.

## Prevention

The guest limits the number of simultaneous handlers. Signals share the same slots.

## Detection

The guest closes a new stream without serving it. A caller may report an early end of the stream or keep retrying. The error doesn't give the limit.

## Handling

### What afakt does

The output follower tries again after a broken stream, but a signal call can fail. The wait ignores an error delivering a signal. The supervisor tries `SIGTERM` and `SIGKILL` after disconnect.

### What to do

Let other commands finish before starting more. If you can't stop the main process, use `delete` for that workload after preserving any files you need.

### Not built yet

The plan reserves control calls and limits commands separately, with a clear error for a refused command.
