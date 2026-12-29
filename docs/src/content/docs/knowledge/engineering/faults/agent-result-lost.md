---
type: Fault
title: Temporal loses an agent launch's result
description: Temporal no longer has the history of a launch. The built-in one deletes it after 24 hours. Without a folder for data, it loses it when the server stops.
x-afakt-id: 01mas3q4txecgtqwv6j21kam8q
x-afakt-fault-status: draft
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
  - file: internal/adapter/outbound/temporalserver/history.go
    names: [history, frontendPort]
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
- **A stop or [a crash](server-crash.md) of a server with the built-in Temporal, but without a folder for data.** Its Temporal keeps the history only in memory, so after a restart it doesn't know any earlier launch. Only a server with PostgreSQL can run without such a folder. Any other one refuses to start. Reproduced at `3d2074c6e` on Linux, when each built-in Temporal still worked like that, with the real server and a worker that used a stand-in for the harness: the result of a finished launch was there before the restart and gone after it.
- **Someone deletes the file with the history,** if the server has [a folder for data](#prevention), or starts the server with another folder. [Deleting the server's folder](server-folder-deleted.md) does that too. This comes from reading the code.
- **A power failure** on a computer whose server has such a folder. After it, the file can lack the newest part of the history, or have damage. A damaged file can also [keep the server from starting](built-in-temporal-cannot-start.md). For its own database, the server makes SQLite wait for the disk's cache on a Mac, but not for this file. This comes from reading the code.

Probability is 4, because the built-in Temporal deletes every finished launch after a day.

## Prevention

With a folder for data, the built-in Temporal keeps its history in the file `builtin-temporal.db` there. On each system, the server has [such a folder by default](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files). In a test on Linux, the server stops while a workflow waits on a timer. After a new start with the same folder, the workflow finishes. Other tests end the server by force, and it starts again with its own database. They don't look at a launch, and nobody has tested yet whether a finished launch keeps its result.

The retention period still applies.

## Detection

A read of the result answers 404 with the problem code `launch-not-found` and the text `no such agent launch`. An ID that no launch ever had gets the same answer.

## Handling

### What afakt does

The server reports that it doesn't know the launch. It doesn't start the launch again.

### What to do

**Before:** save each result that you need within 24 hours after the launch ends, and before you stop the server. Do that with a folder for data too, because no test shows yet that a finished launch keeps its result. Also [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker) before you stop a server with the built-in Temporal, and wait until it ends.

**After the retention period:** leave the worker alone. Send the request again if you still want the work. That starts a second run.

**After a restart of a server with the built-in Temporal:** restart each worker too, because no test shows yet that a running one goes on with the new server. That ends the launch that the worker still runs, and deletes its files. Always start with step 1, also if the server no longer knows any launch.

1. [Check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker) on the worker's own computer. Save its files, and wait until it ends. Don't go by the server's answer. A 404 only means that Temporal no longer has the launch, and its agent can still be at work. Nobody can read the result of that run anymore, so its files are all that you can save.
2. [Read the result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch) of each launch that you need, and save it. After a 202, the launch is still open.
3. Read `temporal` and `namespace` in the server's log. The namespace of the built-in Temporal is always `afakt`. With a folder for data, the address stays the same, unless another program has the port, or `builtin-temporal.port` is missing or damaged. The log then says `Temporal can't have its port from before, so its address is new`, but not if the file is missing or empty. Without a folder, the address is new after each start.
4. When the worker has finished its launch, stop it, and start it again with these values as `--temporal-address` and `--temporal-namespace`. If the address is new, [restart the SSH forward](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) of a remote worker first, and keep the forward's address.
5. Check the worker for [a workload left running](workload-left-running.md#what-to-do). You can't undo deleting it, and its files go too.
6. Read the result again. As long as the answer is 202, don't send the request again, because both launches would run. After a 404, or if the launch ended without the result that you need, send it again if you still want the work. With the reason `repository-unavailable`, the agent didn't run: the launch was in the queue during the restart, and the server [forgot its repository](server-crash.md#effect).

### Not built yet

The plan is for the server to keep each launch in its database, and the launch's content in an object store.
