---
type: Fault
title: A remote worker is unavailable
description: A named worker never polls its Temporal queue, disconnects, or stops sending heartbeats during an agent launch.
x-afakt-id: 01maq5r2w8e3n8p4d6t9v1y2z3
x-afakt-fault-status: draft
generated:
  by: antigravity/gemini
  at: "2026-12-25T19:15:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/boottest/agent_test.go#TestAgentTimeouts"
    shows: stand-in
  - test: "internal/bootstrap/worker/boottest/agent_test.go#TestAgentSingleAttempt"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/bootstrap/worker/run.go
    names: [Run]
  - file: internal/workflow/agent.go
    names: [AgentLauncher, RunAgent]
  - file: internal/workflow/activities/agent.go
    names: [AgentHarness, RunHarness]
---

# A remote worker is unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

An agent launch targets one worker queue, `agents/<name>`. The run can fail when that worker never starts or stops responding while a harness runs, including after losing its Temporal forward.

## Effect

The launch never falls back to another worker. The workflow remains pending until its timeout expires, then fails without starting a second attempt. Severity is 2 because work waits until a person reconnects or restarts the worker.

## Cause

- **The worker didn't start, or uses a different name, address, or namespace.** Each start of a server with the built-in Temporal picks a new port and namespace, so old forwards and workers stop reaching it.
- **The SSH reverse forward dropped or couldn't bind `link.sock`.** OpenSSH doesn't delete a leftover socket file before binding the forward.
- **The worker crashed or stalled while running the activity.** Heartbeats stop arriving before the 60-second heartbeat timeout expires.

Reproduced with stand-in workers and shortened limits in `TestAgentTimeouts` and `TestAgentSingleAttempt`. Probability is 2, a guess.

## Prevention

There's no automatic failover between workers, and `RunAgent` schedules `RunHarness` with one attempt so an uncertain run never starts twice.

## Detection

If no worker polls `agents/<name>`, the workflow ends with a timeout once its schedule-to-close or execution timeout passes. Temporal also times out a running activity after 60 seconds without a heartbeat. Starting `afakt-worker` with `--name` returns an error because polling isn't wired yet.

## Handling

### What afakt does

`RunAgent` doesn't retry failed or timed-out `RunHarness` attempts. A worker refuses a launch addressed to a different worker name with reason `wrong-worker` without starting the harness. `afakt-worker` refuses `--name` until the follow-up change wires Temporal polling and the workload runner.

### What to do

1. Read the current `temporal` and `namespace` values from the server's log.
2. Delete any stale `link.sock` on the remote worker, then re-establish the SSH reverse forwards with `ExitOnForwardFailure=yes`.
3. Restart `afakt worker start --name NAME --temporal-address 127.0.0.1:17233 --temporal-namespace NAMESPACE`.
4. Submit a new launch with a new launch ID if you want to run the prompt again.

### Not built yet

The worker doesn't register itself with the server, and Temporal has no authentication (tbhb-dev/afakt#1391).
