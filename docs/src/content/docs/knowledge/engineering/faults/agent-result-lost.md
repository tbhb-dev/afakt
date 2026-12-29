---
type: Fault
title: Temporal loses an agent launch's result
description: Temporal no longer has the history of a launch. The built-in one deletes it after 24 hours. Without a folder, it loses it when the server stops.
x-afakt-id: 01mas3q4txecgtqwv6j21kam8q
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-26T12:05:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/agent/launch_test.go#TestEnding"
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
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 4 | 16, critical | Reproduced | Stand in |

The server doesn't keep results itself. It reads each one from the history of the launch in Temporal, and Temporal can lose that history.

## Effect

Nobody can read what the agent wrote or how it ended. afakt removes the run's workload after the run, so the agent's work is gone, and severity is 4. Someone has to repeat the run and its model requests.

## Cause

- **The retention period ends.** The built-in Temporal deletes a launch's history about 24 hours after the launch ends, even if the server keeps running. Another Temporal service does so after the retention period of its namespace. This comes from reading the code.
- **A server without a folder for the built-in Temporal stops or [crashes](server-crash.md).** The history is then only in memory, so after a restart it doesn't know any earlier launch. Reproduced at `3d2074c6e` on Linux with the real server and a worker that used a stand-in for the harness: the result of a finished launch was there before the restart and gone after it.

Probability is 4, because the built-in Temporal deletes every finished launch after a day.

## Prevention

None.

## Detection

A read of the result answers 404 with the problem code `launch-not-found` and the text `no such agent launch`. An ID that no launch ever had gets the same answer.

## Handling

### What afakt does

The server reports that it doesn't know the launch. It doesn't start the launch again.

### What to do

**Before:** save each result that you need within 24 hours after the launch ends, and before you stop the server.

**After the retention period:** leave the worker alone. Send the request again if you still want the work. That starts a second run.

**After a restart of a server that kept the history in memory:** its address is new, so each worker has to restart too. That ends a run that the worker still has, but nobody could read that run's result anyway.

1. Read `temporal` and `namespace` in the server's log.
2. Start the worker again with these values as `--temporal-address` and `--temporal-namespace`. For a remote worker, [restart the SSH forward](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) first, and keep the forward's address.
3. Check the worker for [a workload left running](workload-left-running.md#what-to-do). You can't undo deleting it, and its files go too.
4. Send the request again if you still want the work.

### Not built yet

The plan is for the server to keep each launch in its database, and the launch's content in an object store.
