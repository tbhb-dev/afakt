---
type: Fault
title: Temporal loses an agent launch's history
description: The server can no longer read the Temporal history for an accepted agent launch.
x-afakt-id: 01mar49h3redy8v0nfdhd937jd
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-26T02:53:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/temporalserver/agent_internal_test.go#TestAgentResultIdentity"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/server/temporal.go
    names: [startTemporal]
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [Result, agentResult]
---

# Temporal loses an agent launch's history

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 1 | 3 | Read in code | Stand in |

The server reads an agent's result from its Temporal workflow history. The built-in Temporal service keeps that history in memory.

## Effect

The caller loses access to the result and may have to repeat the work and its model requests. An activity that was already running may continue on its worker.

## Cause

Restarting an afakt server that uses built-in Temporal creates a new in-memory service. A history can also expire under an external Temporal service's retention policy. The adapter test simulates a missing history. Probability is 1, a guess.

## Prevention

Save the result when it arrives. To keep histories across server restarts, use an external Temporal service with durable storage and a retention period that covers the runs you need.

## Detection

The result route answers 404 with `launch-not-found` when Temporal has no history for the launch. A 503 with `temporal-unavailable` means the server couldn't get an answer from Temporal.

## Handling

### What afakt does

The server reports the missing history. On a failed read it leaves the workflow alone.

### What to do

Check that the server uses the expected Temporal service and namespace. Check the worker that took the launch for any remaining workload before repeating the launch. [Read the result by its original launch ID.](../../../manual/reference/commands/afakt/afakt-server-start.1.md#run-claude-on-a-named-worker)

### Not built yet

Recovery of a result after Temporal loses its workflow history.
