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
  - test: "internal/app/agent/run_test.go#TestRunnerCapture"
    shows: stand-in
  - test: "internal/app/agent/run_test.go#TestRunnerLeftover"
    shows: stand-in
  - test: "internal/app/agent/run_test.go#TestRunnerLeftoverHang"
    shows: stand-in
  - test: "internal/app/agent/run_test.go#TestClaudeOutputLimits"
    shows: stand-in
  - test: "internal/app/agent/codex_test.go#TestRunnerCodexEvents"
    shows: stand-in
  - test: "internal/app/agent/agy_test.go#TestRunnerAgyEvents"
    shows: stand-in
  - test: "internal/app/agent/streams_test.go#TestReaderParity"
    shows: stand-in
  - test: "internal/app/agent/output_internal_test.go#TestReaderBounds"
    shows: stand-in
  - test: "internal/app/workload/attend_internal_test.go#TestAttachedCleanup"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/localworkload_test.go#TestRunMain"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/agent/run.go
    names: [Launch, conclude, checkRemoval]
  - file: internal/app/agent/output.go
    names: [OutputReader, answerReader, lines, eventReport, codexEvents, agyEvents]
  - file: internal/app/workload/attend.go
    names: [AttendHeadless]
  - file: internal/app/workload/start.go
    names: [RunMain]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/workflow/activities/agent.go
    names: [RunHarness]
---

# An agent run's result is incomplete

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real guest, Stand in |

A headless run starts an agent in a new workload. Its result can have partial output or a missing exit status.

## Effect

After afakt removes the workload, its files and any missing output are gone. Without the exit status, the caller can't tell whether the agent finished. Severity is 4 because people lose that work, and someone may have to repeat the run.

## Cause

- A stand-in for Claude Code wrote more than 256 KiB to standard output and more than 16 KiB to standard error. Only excess standard output failed the run. Once standard error fills up, the result has no room for further command refusals.
- **Codex's answer is over 256 KiB.** For Codex, the limit of standard output counts its last answer alone, not its events. The result keeps the first 16 KiB of standard error, and more than that doesn't make it incomplete. afakt skips a line of events over 2 MiB, so an answer on such a line is missing from the result.
- **The answer of `agy` is over 256 KiB.** It counts and skips lines as for Codex. An answer on a skipped line is missing, and without an earlier result, the run ends with `harness-failed`.
- **The caller cancels the run or its time limit passes.** afakt stops reading and stops the workload. Canceling a run in a real guest reproduced this fault.
- **The output stream ends without an exit status,** for example because [it breaks](main-output-stream-breaks.md) or [the workload ends](workload-ends-during-command.md).

Probability is 2, a guess.

## Prevention

The agent starts after the reader connects. The capture writers keep a fixed amount of data in memory and discard excess bytes in the same write call.

## Detection

If the exit status arrives, and the answer of a harness exceeds 256 KiB, the result keeps the status and reports `failed` with `output-too-large`. If the stream ends without a status, the result reports `lost` with `exit-unknown`. If the working deadline passed before a status arrived, it reports `timed-out` with `time-limit`. In both cases the exit status is null. If the workload never started, the result has only `workload-not-started`, and the worker's log has the reason under the launch ID.

## Handling

### What afakt does

afakt attempts removal and closes the pipe that the supervisor watches. If removal is unconfirmed, the outcome is `failed` even after exit status 0, and [the workload may still run](workload-left-running.md). A `timed-out` or `lost` run without a confirmed removal gets `-workload-may-still-run` at the end of its reason. A result with `output-too-large` doesn't say whether the removal worked. Callers read the result from the server's result route.

### What to do

If the reason is `output-too-large` or ends in `-workload-may-still-run`, look for the result's workload ID on the worker's computer, as for [a workload left running](workload-left-running.md#what-to-do). You can't undo `delete`, and the files go too, so [copy what you need](main-process-ends-first.md#what-to-do) first.

Then start a new run, which repeats the work and its model requests. After excess output or a timeout, give it a smaller task or ask for a shorter answer.

### Not built yet

The plan is to keep the agent's transcript outside the workload, so that it's still there after the run. That copy has [limits of its own](../architecture/agents/spec/rendering.md#a-stored-copy-and-its-limits). Whether real runs stay within them is unproven.
