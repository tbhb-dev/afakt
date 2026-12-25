---
type: Fault
title: An agent run's result is incomplete
description: The output of a headless agent run is larger than its result keeps, or the run ends without an exit status.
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
    names: [attend]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [RunMain]
---

# An agent run's result is incomplete

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Real guest, Stand in |

A headless agent run gives back one result, with the output and the exit status of the agent. The result can lack a part of the output, or the status.

## Effect

afakt removes the workload after the run, so nobody can get the missing output or the agent's files back. The result never says `succeeded`. Severity is 3 because someone has to run the agent again, and pay for its model requests again.

## Cause

- **The output passes a limit of the result,** which is 256 KiB of standard output or 16 KiB of standard error. afakt reads and drops the rest, so the agent can finish. Reproduced by hand with a stand-in agent in a real guest.
- **The output stream ends without an exit status,** for example because [it breaks](main-output-stream-breaks.md) or [the workload ends](workload-ends-during-command.md).
- **The caller's time limit passes** before the status arrives. Reproduced by hand in the same way.

Probability is 2, a guess.

## Prevention

Nobody can know in advance how much an agent writes. The limits exist so that a caller can pass a result on.

## Detection

The reason in the result is `output-too-large`, with the outcome `failed` and the exit status if it arrived. Without a status, the reason is `exit-unknown` with the outcome `lost`, or `time-limit` with the outcome `timed-out`.

## Handling

### What afakt does

A result has the first part of each output. afakt then removes the workload, and doesn't run the agent again. If it can't confirm the removal, the outcome is `failed` even after exit status 0, and [the workload may still run](workload-left-running.md).

### What to do

Ask the agent for a shorter answer, or for less work, and start a new run. A new run repeats the work and its model requests.

### Not built yet

Nobody has decided how to keep output beyond the limits.
