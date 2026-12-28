---
type: Fault
title: An agent run's result is incomplete
description: A headless agent run exceeds an output limit or ends without an exit status.
x-afakt-id: 01maq0403se46tp5dh91e07w21
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T16:21:36Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/agent_test.go#TestAgentCapture"
    shows: stand-in
  - test: "internal/app/workload/attend_internal_test.go#TestAttachedCleanup"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/localworkload_test.go#TestRunMain"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workload/agent.go
    names: [Launch, canceled, logError, conclude]
  - file: internal/app/workload/attend.go
    names: [AttendHeadless]
  - file: internal/app/workload/start.go
    names: [RunMain]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/workflow/activities/agent.go
    names: [RunHarness, checkRemoval]
---

# An agent run's result is incomplete

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real guest, Stand in |

A headless run starts an agent in a new workload. Its result can have partial output or a missing exit status.

## Effect

After afakt removes the workload, its files and any missing output are gone. Without the exit status, the caller can't tell whether the agent finished. Severity is 4 because people lose that work, and someone may have to repeat the run.

## Cause

- The capture test uses a stand-in runner to exceed the 256 KiB standard output limit and the 16 KiB standard error limit. In each case, afakt keeps only the bytes within the limit.
- **The caller cancels the run or its time limit of 5 minutes passes.** afakt stops reading and stops the workload. Canceling a run in a real guest reproduced this fault.
- **The output stream ends without an exit status,** for example because [it breaks](main-output-stream-breaks.md) or [the workload ends](workload-ends-during-command.md).

Probability is 2, a guess.

## Prevention

The agent starts after the reader connects. The capture writers keep a fixed amount of data in memory and discard excess bytes in the same write call.

## Detection

If the exit status arrives and either output exceeds its limit, the result keeps the status and reports `failed` with `output-too-large`. If the stream ends without a status, the result reports `lost` with `exit-unknown`. If the working deadline passed before a status arrived, it reports `timed-out` with `time-limit`. In both cases the exit status is null. A workload that never started leaves only `workload-not-started` in the result. The worker's log has `agent workload didn't start` with the error, under the launch ID.

Every other run with an error gets `agent launch ended with an error` there. Its entry has the launch ID, the workload's ID, the error, and the result's reason as `afakt.result.reason`, which never ends in `-workload-may-still-run`. Such runs include those with the reason `exit-unknown`, `time-limit`, or `workload-not-removed`. After a cancel, only a failed removal or an earlier error leaves an entry. Excess output counts only after a failed removal. This entry then says both. An agent's own exit status isn't an error, so by itself it never reaches the log.

## Handling

### What afakt does

afakt attempts removal and closes the pipe that the supervisor watches. If removal is unconfirmed, the outcome is `failed` even after exit status 0, and [the workload may still run](workload-left-running.md). A `timed-out` or `lost` run without a confirmed removal gets `-workload-may-still-run` at the end of its reason. A result with `output-too-large` doesn't say whether the removal worked. The worker's log has an entry for that launch only if the run had an error, such as a failed removal. Callers read the result from the server's result route.

### What to do

If the reason is `output-too-large` or ends in `-workload-may-still-run`, look for the result's workload ID on the worker's computer, as for [a workload left running](workload-left-running.md#what-to-do). You can't undo `delete`, and the files go too, so [copy what you need](main-process-ends-first.md#what-to-do) first.

Then start a new run, which repeats the work and its model requests. After excess output or a timeout, give it a smaller task or ask for a shorter answer.

### Not built yet

The plan is to keep the agent's transcript outside the workload, so that it's still there after the run.
