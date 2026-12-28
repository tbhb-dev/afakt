---
type: Fault
title: An agent launch ends without a valid result
description: The workflow of an agent launch fails, or ends with a result that the server can't read or trust.
x-afakt-id: 01mawx618cfpkb5zhabs9z863s
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-27T23:25:44Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/launch/launch_test.go#TestTrust"
    shows: stand-in
  - test: "internal/app/launch/launch_test.go#TestEnding"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentTimeouts"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/launch/launch.go
    names: [Result, trusted, ending]
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [Result, ending]
---

# An agent launch ends without a valid result

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 1 | 4, critical | Reproduced | Stand in |

A worker reports the result of a launch through Temporal. The workflow can also end without a result, or with one that the server refuses.

## Effect

The caller doesn't learn what the agent did, and gets neither its output nor its exit status. The workload may still run. Severity is 4 because people can lose the agent's work, and someone may have to repeat the run.

## Cause

- **The workflow fails.** Someone can end it in Temporal, for example. A test with the built-in Temporal reproduced that.
- **The server can't decode the result.** This comes from reading the code.
- **The result has the ID of another launch,** or an outcome that afakt's own worker never reports.
- **The result claims success** without exit status 0, or together with a reason for a failure.

Tests with a stand-in for Temporal cover the last two. Probability is 1, because afakt's own worker doesn't report such results. That's a guess.

## Prevention

None.

## Detection

A read of the launch's result answers 200 with the outcome `lost`. After a failed workflow, the reason is `execution-failed-workload-may-still-run`. For a result that the server can't decode or refuses, it's `result-invalid-workload-may-still-run`.

## Handling

### What afakt does

The server never passes on a result that it refuses, and never counts such a launch as a success. It doesn't start the launch again.

### What to do

Look for the launch ID in the worker's log. Check the worker for a workload of the launch, as [for a workload left running](workload-left-running.md). Then send the request again if you still want the work. That starts a second run.

### Not built yet

The server's log doesn't say why it refused a result.
