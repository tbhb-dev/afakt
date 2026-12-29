---
type: Fault
title: A remote worker is unavailable
description: A named worker doesn't poll its Temporal queue, disconnects, or stops sending heartbeats during an agent launch.
x-afakt-id: 01maq5r2w8e3n8p4d6t9v1y2z3
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-25T20:09:25Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentWorker"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentTimeouts"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentSingleAttempt"
    shows: stand-in
  - test: "internal/app/agent/run_test.go#TestRunnerLeftover"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/limits_test.go#TestAgentLaunchNumbers"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/limits_test.go#TestAgentWait"
    shows: stand-in
  - test: "internal/adapter/outbound/temporalserver/agent_test.go#TestAgentHistory"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentSlotWait"
    shows: stand-in
  - test: "internal/app/workload/slot_test.go#TestGateLongHold"
    shows: stand-in
  - test: "internal/app/workload/slot_test.go#TestGateOrders"
    shows: stand-in
  - test: "internal/bootstrap/worker/worker_internal_test.go#TestRunRenamed"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/worker/worker.go
    names: [Run]
  - file: internal/adapter/inbound/temporalworker/worker.go
    names: [Run, Gate]
  - file: internal/adapter/inbound/temporalworker/slots.go
    names: [PollOptions]
  - file: internal/app/workload/slot.go
    names: [Gate]
  - file: internal/app/workerreport/workerreport.go
    names: [Reporter]
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [ending, scheduled]
  - file: internal/adapter/outbound/vmprovider/slot.go
    names: [HeldSlots]
  - file: internal/app/agent/launch.go
    names: [Result, ending]
  - file: internal/app/agent/run.go
    names: [checkRemoval]
  - file: internal/workflow/agent.go
    names: [AgentLauncher, RunAgent]
  - file: internal/workflow/activities/agent.go
    names: [AgentHarness, RunHarness]
---

# A remote worker is unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

An agent launch goes to one Temporal task queue, `agents/<name>`. A worker may stop polling that queue or stop sending heartbeats while a harness runs.

## Effect

If the worker goes away during a run, the caller loses the agent's output and exit status. Severity is 4 because people lose the agent's work, and someone may have to repeat the run. If no worker has started the launch, the caller loses only time.

## Cause

- No worker polls the selected queue. A stopped worker, a [Mac that sleeps](mac-sleeps.md), or a mismatched queue name or namespace can leave a launch waiting. A worker on Linux takes no launches yet, and one that names it waits too.
- The worker waits for an old workload. Its supervisor still runs, such as after a restart of the worker, and polling starts only after that workload has ended.
- The worker is busy. It runs one launch at a time. A later launch waits for it, and fails if the worker is still busy an hour after its submission. One run can last longer than that.
- The worker can't take its own slot at the start of a run, such as on a full disk or in a folder that it may not write. That run fails before its agent starts, with `reserve worker slot` or `record worker workload`.
- The activity runs past its deadline or stops sending heartbeats. A worker crash or lost connection can keep Temporal from receiving them.
- The server with the built-in Temporal is away for more than some seconds, after [a crash](server-crash.md) or a stop, while the worker keeps running. The worker sends a heartbeat every 10 seconds, and the Temporal library in it ends the agent if one doesn't get through within about 5 seconds. A heartbeat may take 10 seconds, but the library gives its call only half of the time that's left. A trial with version 1.44.0 of the library and a stand-in for Temporal showed the 5 seconds. It also gives up on a result that it can't deliver within some seconds.

The last cause has trials on Linux with the real server, a folder for data, and a stand-in for the agent. At `fdce40029`, a `SIGKILL` ended the server, and a new one started on the same folder:

| The agent | The next server started after | The launch |
| --- | --- | --- |
| Ran through the outage | 0 or 5 seconds | Succeeded |
| Ran through the outage | 12, 20, or 200 seconds | Was `lost` |
| Ended 1 second after the `SIGKILL` | 6 or 21 seconds | Was `lost` |

In an earlier trial at `97af0234a`, an agent also got through 8 seconds, and a result got through 5 seconds. In each trial at `fdce40029`, the same worker process connected to the new server and took a new launch. Nobody has tried this with a worker on another computer, or with a real agent.

The embedded Temporal test reproduces empty queues, a stalled runner and a missed heartbeat with short timeouts. Probability is 2, a guess.

## Prevention

The activity rejects a launch addressed to a different worker. Temporal allows one activity attempt, so a failure or timeout can't cause a retry. The supervisor keeps the slot locked until it exits. Before each poll, a worker looks at the lock of every name that it had in its folder, and polls only once all are free. A replacement worker, also a renamed one, and a worker after a launch wait that way. Waiting has no time limit, and health checks and reports go on meanwhile. A lock that the worker can't read or try counts as taken.

## Detection

A 202 response to a launch means that Temporal accepted it. The worker may still be away.

A worker has an hour from the submission to take the launch. If it comes back after more than an hour, it takes no launch from before. Once a worker takes it, the run has the whole [time limit](../../../manual/reference/commands/afakt/afakt-server-start.1.md#start-an-agent-launch) of the request, and its activity a minute more to remove the workload. The server ends the launch's workflow an hour, the time limit, and 2 minutes after the submission. Temporal also times out a running activity after a minute without a heartbeat.

A read of the launch's result answers 202 while its workflow is open. After that, the outcome is `timed-out` or `lost`, with a reason such as one of these:

- `activity-not-started`: no worker ran it.
- `heartbeat-timeout-workload-may-still-run`: the worker stopped sending heartbeats during the run, or the server was away for more than some seconds. A read says this about a minute after the last heartbeat.
- `execution-timeout-workload-may-still-run`: the time ran out, and a worker may have had the launch. The server also says this if it can't read the launch's history.

After a run times out or loses its exit status, the worker may log `agent workload remains after launch` or `agent workload removal could not be confirmed`, with the workload ID.

A waiting worker reports `Ready` false with the reason `LegacyWorkloadBusy`. Its log has one line with the IDs of the workloads in the way:

```text
worker slot check
```

A lock that it can't read or try gives the same line as a warning, with the `error`. Once all locks are free, it logs:

```text
worker slot free
```

Queued launches stay in the queue meanwhile, within the hour that each one has.

A worker also exits if Temporal doesn't answer at its start, with `worker: dial Temporal: failed reaching server`. The error for a namespace that Temporal doesn't know has `start Temporal worker: failed reaching server` and the namespace's name. A running worker can lose its namespace too, for example when its SSH forward leads to another Temporal service that doesn't have it. After about two minutes, it logs `Worker received non-retriable error. Shutting down.` and exits.

## Handling

### What afakt does

When someone reads the result, the server reports the launch as `timed-out` or `lost`. afakt doesn't start it again. If Temporal gave up on the launch, the result has only the launch ID, the outcome, and the reason.

If the worker itself ends a run as `timed-out` or `lost` and knows the workload's ID, it checks that workload. If the workload remains, or if the check can't confirm its removal, the worker logs a warning and ends the reason with `-workload-may-still-run`.

### What to do

1. [Read the launch's result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch), and save any output in it.
2. If the reason, a warning, or a `worker slot check` line says that a workload may remain, look for it [on the worker's computer](workload-left-running.md#what-to-do). You can't undo `delete`, which ends everything in it and removes its files, so [copy what you need](main-process-ends-first.md#what-to-do) first.
3. Check that the worker runs and polls the right queue in the server's current Temporal namespace. The server's log lines have the current `temporal` and `namespace`. With the built-in Temporal, the namespace is always `afakt`. Its address stays the same if the server has a folder for data, unless another program has the port at a start, or the file with the port is missing or damaged. Without such a folder, each start changes the address and [loses the earlier launches](agent-result-lost.md).
4. If the worker reports `LegacyWorkloadBusy` and doesn't run a launch of its own, an old workload has its slot. It takes launches by itself once that one ends. Otherwise, save its files and delete it, as [a restart describes](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#crashes-and-restarts-during-a-run). If the worker runs with the right values and takes launches, leave it running, and go on with step 6. Before you stop a worker that still runs, [check it for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save the launch's files, and wait until it ends. Stopping the worker ends the launch and deletes those files. Do this also after a 404, which doesn't show that the worker is free.
5. A remote worker keeps the address of its [SSH forward](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker), so restart the forward first if it leads to an old address. Then, if the worker stopped or has the wrong values, start it again with the same name. A restart of the server alone isn't a reason, if the address is the same: in tests, a worker on the server's computer connected again by itself. If a worker on another computer doesn't take launches after that, start it again too. After a restart of a server with the built-in Temporal, [the steps for its launches](agent-result-lost.md#what-to-do) apply too. Launches still in the queue run after that, if you sent their requests less than an hour before the worker takes them.
6. Read the result again. As long as the answer has status 202, the launch is still in the queue or at work, so don't send the request again, because both launches would run.
7. If the launch has ended without the result that you need, you can send the request again. Unless the reason is `activity-not-started` or `repository-unavailable`, the agent may have done part of it already.

### Not built yet

The plan is that a silent worker doesn't end a launch anymore. After a minute, the launch [shows as unreachable](../architecture/workloads/scheduling.md#failures) and goes on. Only a person ends it.
