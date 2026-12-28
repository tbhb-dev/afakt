---
type: Fault
title: Temporal loses an agent launch's result
description: Temporal no longer has the history of a launch, such as after a restart of the server with the built-in Temporal.
x-afakt-id: 01mas3q4txecgtqwv6j21kam8q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-26T12:05:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/launch/launch_test.go#TestEnding"
    shows: stand-in
  - test: "internal/adapter/outbound/temporalserver/agent_test.go#TestAgentResultIdentity"
    shows: stand-in
  - test: "internal/adapter/inbound/httpapi/agent_test.go#TestLaunchResult"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [Result, readError]
  - file: internal/adapter/outbound/temporalserver/running.go
    names: [Open]
---

# Temporal loses an agent launch's result

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

The server doesn't keep results itself. It reads each one from the history of the launch in Temporal, and Temporal can lose that history.

## Effect

Nobody can read what the agent wrote or how it ended. afakt removes the run's workload after the run, so someone has to repeat the run and its model requests. Severity is 3 for that reason.

## Cause

- **Someone stops a server that uses the built-in Temporal,** which keeps its history only in memory. After a restart, it doesn't know any earlier launch, including the finished ones. Reproduced at `3d2074c6e` on Linux with the real server and a worker that used a stand-in for the harness: the result of a finished launch was there before the restart and gone after it.
- **Another Temporal service deletes the history,** such as when its retention period ends. This comes from reading the code.

Probability is 3, because people restart servers from time to time.

## Prevention

None.

## Detection

A read of the result answers 404 with the problem code `launch-not-found` and this text:

```text
no such agent launch
```

An ID that no launch ever had gets the same answer.

## Handling

### What afakt does

The server reports that it doesn't know the launch. It doesn't start the launch again.

### What to do

Read the results that you need before you stop the server. After a loss, start the worker again with the server's new address, and check the worker for a workload of the launch, as [for a workload left running](workload-left-running.md). Then send the request again if you still want the work. That starts a second run.

### Not built yet

The plan is for the server to keep each launch and its result in its database.
