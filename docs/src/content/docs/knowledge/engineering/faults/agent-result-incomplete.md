---
type: Fault
title: An agent run's result is incomplete
description: A headless run of an agent in a workload ends without the exit status of the agent.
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
  - test: "internal/bootstrap/localworkload/attend_test.go#TestAttachedCleanup"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestRunMain"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/attend.go
    names: [attend]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [RunMain]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
---

# An agent run's result is incomplete

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Real guest, Stand in |

A headless run starts an agent in a new workload, and gives its caller the output and the exit status. The run can end before the status arrives.

## Effect

afakt removes the workload after the run, so nobody can get the missing output or the agent's files back. Without the exit status, the caller can't tell whether the agent finished. Severity is 3 because someone has to run the agent again, and pay for its model requests again.

## Cause

- **The caller cancels the run or its time limit passes.** afakt then gives up the output and stops the workload. Reproduced by canceling a run in a real guest.
- **The output stream ends without an exit status,** for example because [it breaks](main-output-stream-breaks.md) or [the workload ends](workload-ends-during-command.md).

Probability is 2, a guess.

## Prevention

The agent starts only when the run is there to read its output, so the beginning of the output always arrives.

## Detection

The run returns the status -1 with an error. After a cancel or a time limit, the error says `the command's streams were given up`.

## Handling

### What afakt does

It stops the workload and removes it, then closes the pipe that the supervisor watches, and doesn't run the agent again. If it can't confirm the removal, it returns an error even with a status, and [the workload may still run](workload-left-running.md).

### What to do

Start a new run, which repeats the work and its model requests.

### Not built yet

Nobody has decided how to keep the output of a run that stops.
