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
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/run_test.go#TestRunStopOnInterruptAfterCreate"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/run.go
    names: [Run, stopWorkload]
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

`afakt-next workload run` tries to stop its workload after an interrupt or an error reading the output or instance status. The server can refuse the stop or fail to answer.

## Effect

The workload might keep running after the client exits. A person has to check its state and take action if the command should end, so severity is 2.

## Cause

The server can go away or fail to answer within 10 seconds. At `34d3ee340` a stand-in refuses the stop and the test checks the warning. The time limit comes from reading the code. Probability is 2, a guess.

## Prevention

The stop request has its own deadline. Canceling the read leaves that deadline intact.

## Detection

The client prints `warning: could not stop workload` with the workload ID and the reason.

## Handling

### What afakt does

It returns 2 for an interrupt or 125 for its own error. The exit status describes the run command's failure, and the warning describes the stop attempt.

### What to do

Once the server answers again, check `afakt-next workload view ID` using the ID in the warning and the same socket. To end a running workload, use `afakt-next workload stop ID`.

### Not built yet

The [plan](../architecture/workloads/command-execution.md#detach-from-a-command) has a server-side disconnect check for a foreground run.
