---
type: Fault
title: A remote worker is unavailable
description: A named worker never polls its Temporal queue, disconnects, or stops sending heartbeats during an agent launch.
x-afakt-id: 01maq5r2w8e3n8p4d6t9v1y2z3
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-25T20:09:25Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentWorker"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentTimeouts"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentSingleAttempt"
    shows: stand-in
  - test: "internal/adapter/outbound/temporalserver/agent_test.go#TestAgentHistory"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestSupervisorHoldsTheLock"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentSlotWait"
    shows: stand-in
  - test: "internal/adapter/inbound/temporalworker/servertest/agent_test.go#TestAgentSlotTimeout"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/bootstrap/worker/worker.go
    names: [Run]
  - file: internal/adapter/inbound/temporalworker/worker.go
    names: [Run, Slot]
  - file: internal/adapter/inbound/temporalworker/slots.go
    names: [AgentWorkerOptions]
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [ending, scheduled]
  - file: internal/workflow/agent.go
    names: [AgentLauncher, RunAgent]
  - file: internal/workflow/activities/agent.go
    names: [AgentHarness, RunHarness]
---

# A remote worker is unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

An agent launch goes to one Temporal task queue, `agents/<name>`. A worker may stop polling that queue or stop sending heartbeats while a harness runs.

## Effect

The launch stays on the selected queue. If an attempt starts and then stops responding, the caller may have no exit status or output. Severity is 2 because work waits for the deadline and someone may need to reconnect the worker.

## Cause

- No worker polls the selected queue. A stopped worker or a mismatched queue name or namespace can leave a launch waiting.
- The worker is busy. It runs one launch at a time. A later launch waits for it, and fails if its timeout passes first.
- The activity runs past its deadline or stops sending heartbeats. A worker crash or lost connection can keep Temporal from receiving them.

The embedded Temporal test reproduces empty queues, a stalled runner and a missed heartbeat with short timeouts. Probability is 2, a guess.

## Prevention

The activity rejects a launch addressed to a different worker. Temporal allows one activity attempt, so a failure or timeout can't cause a retry. The supervisor keeps the slot locked until it exits. A replacement worker waits for that lock before polling, and a running worker waits for it after each launch ends before polling for the next one.

## Detection

Once a workflow starts, its activity can spend at most an hour waiting and running, and at most six minutes running. A shorter workflow execution timeout cuts both limits. Temporal times out a running activity after a minute without a heartbeat. When no worker polls for the workflow itself, the workflow execution timeout applies. The server's is 61 minutes, so it cuts neither limit. A 202 response means Temporal accepted the launch. The worker may still be away.

A read of the launch's result answers 202 while its workflow is open. Then it has the outcome `timed-out` or `lost`, with a reason such as `activity-not-started` or `heartbeat-timeout-workload-may-still-run`.

After the workflow itself timed out, the server reads its history to see whether a worker could have got the launch. If that read fails, the reason is `execution-timeout-workload-may-still-run`, even if no worker had it.

After a launch times out or loses its exit status, the worker may log `agent workload remains after launch` or `agent workload removal could not be confirmed`, with the workload ID. Only a worker that polls the queue can log them.

On restart and after each launch ends, the worker logs `worker slot check` with its ID. After two minutes with a busy slot, the worker stops polling, fails, and names the workload. Queued launches stay in the queue.

## Handling

### What afakt does

When the runner returns `timed-out` or `lost` with a workload ID, the activity checks that ID. If the workload remains, or if the check can't confirm its removal, the worker logs a warning and ends the reason with `-workload-may-still-run`. If Temporal loses the activity before it can return, there may be no workload ID in the result.

### What to do

Read the launch's result. Check that the worker is polling the expected queue in the server's current Temporal namespace. Look for the workload named in a startup error or cleanup warning and follow [the steps for a workload left running](workload-left-running.md) if it remains. Review any partial output before submitting another launch.

### Not built yet

Nobody has decided about more. The built-in Temporal has no sign-in (`tbhb-dev/afakt#1391`), and the worker doesn't check who submitted a launch to its queue.
