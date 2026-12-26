---
type: Fault
title: An agent run's result is incomplete
description: A headless agent run exceeds an output limit or ends without an exit status.
x-afakt-id: 01maq0403se46tp5dh91e07w21
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T16:21:36Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/agent_test.go#TestAgentCapture"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/attend_test.go#TestAttachedCleanup"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestRunMain"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workload/agent.go
    names: [Launch, conclude]
  - file: internal/bootstrap/localworkload/attend.go
    names: [attendHeadless]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [RunMain]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
---

# An agent run's result is incomplete

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Real guest, Stand in |

A headless run starts an agent in a new workload. Its result can have partial output or a missing exit status.

## Effect

After afakt removes the workload, its files and any missing output are gone. Without the exit status, the caller can't tell whether the agent finished. Severity is 3 because someone may have to repeat the run and its model requests.

## Cause

- The capture test uses a stand-in runner to exceed the 256 KiB standard output limit and the 16 KiB standard error limit. In each case, afakt keeps only the bytes within the limit.
- **The caller cancels the run or its time limit passes.** afakt stops reading and stops the workload. Canceling a run in a real guest reproduced this fault.
- **The output stream ends without an exit status,** for example because [it breaks](main-output-stream-breaks.md) or [the workload ends](workload-ends-during-command.md).

Probability is 2, a guess.

## Prevention

The agent starts after the reader connects. The capture writers keep a fixed amount of data in memory and discard excess bytes in the same write call.

## Detection

If the exit status arrives and either output exceeds its limit, the result keeps the status and reports `failed` with `output-too-large`. If the stream ends without a status, the result reports `lost` with `exit-unknown`. If the working deadline passed before a status arrived, it reports `timed-out` with `time-limit`. In both cases the exit status is null. If the workload never started, the result has only `workload-not-started`, and the worker's log has the reason under the launch ID.

## Handling

### What afakt does

afakt attempts removal and closes the pipe that the supervisor watches. If removal is unconfirmed, the outcome is `failed` even after exit status 0, and [the workload may still run](workload-left-running.md). A `timed-out` or `lost` run without a confirmed removal gets `-workload-may-still-run` at the end of its reason. Callers read the result from the server's result route.

### What to do

For excess output, ask for a shorter answer or a smaller task before starting a new run. A new run repeats the work and its model requests.

### Not built yet

Retrieving a full transcript would require keeping it outside the workload.
