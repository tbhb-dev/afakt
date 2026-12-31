---
type: Fault
title: The server doesn't confirm a workload stop
description: A run command requested a stop, but the workload may still be running.
x-afakt-id: 01mb4vd90reaktfsggynrb2dnf
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-31T01:28:37Z"
x-afakt-fault-step: stop
x-afakt-fault-leads-to: cannot-stop
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/signals_test.go#TestRunSecondSignal"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/run.go
    names: [stopWorkload]
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/attend.go
    names: [interrupt, unwritten]
  - file: internal/modules/workloads/internal/cli/afakt/workload/stop/stop.go
    names: [Instance]
x-afakt-relations:
  handled-by: [../../../../../systems/run-command.yaml]
  can-cause: [workload-left-running.md]
---

# The server doesn't confirm a workload stop

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Run command](../../../../../systems/run-command.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

`afakt-next workload run` tries to stop its workload after an interrupt or a failed write of its output. The server can refuse the stop or fail to answer.

## Effect

After a first interrupt, `run` goes on waiting, so a person sees that the command still runs. After a second one, or a failed write, the workload might keep running for up to 30 seconds after the client exits, until [the server stops it](run-client-disconnects.md). A person has to check its state and take action if the command should end, so severity is 2.

## Cause

The server can go away or fail to answer within 10 seconds, or 2 seconds for a second interrupt. A stand-in refuses the stop. The time limit comes from reading the code. Probability is 2, a guess.

## Prevention

The stop request has its own deadline. Canceling the read leaves that deadline intact.

## Detection

The client prints `warning: could not stop workload` with the workload ID and the reason.

## Handling

### What afakt does

A first interrupt leaves it waiting. It returns 2 after a second one, or 125 for its own error. The exit status describes the run command's failure, and the warning describes the stop attempt.

### What to do

Once the server answers again, check `afakt-next workload view ID` using the ID in the warning and the same socket. To end a running workload, use `afakt-next workload stop ID`.

### Not built yet

A worker that has lost its connection to the server doesn't get a stop until it has one again. `run` doesn't say so.
