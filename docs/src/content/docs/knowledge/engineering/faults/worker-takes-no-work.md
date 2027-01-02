---
type: Fault
title: A worker reports but takes no work
description: The server takes back the reservation after two minutes, and marks the worker until it asks its queue for work again.
x-afakt-id: 01mb1yqx8yf9fbdprvtqm08cww
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T22:40:00Z"
x-afakt-fault-step: prepare
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/temporalserver/polling_test.go#TestLastPoll"
    shows: real-service
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestStore"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/workers/watch.go
    names: [Look, clear]
  - file: internal/adapter/outbound/store/records/stale.go
    names: [act]
  - file: internal/adapter/outbound/temporalserver/running.go
    names: [LastPoll]
---

# A worker reports but takes no work

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 2 | 1 | 2 | Reproduced | Real service, Stand in |

A worker's reports arrive, but it doesn't start to prepare a reserved instance. No route creates or reserves an instance yet, and no worker polls a queue for workloads.

## Effect

The instance waits again, without a delay before its next try. The worker gets no further work while it has the mark. Severity is 2, because it costs time and no work.

## Cause

Reports go through the server's socket, and work comes through Temporal. Either the worker lost its connection to Temporal, or the part of its program that polls the queue has stopped. Probability is 1, a guess.

## Prevention

Keep the connection from the worker's host to Temporal open.

## Detection

None from the server's log. [`afakt worker list`](../../../manual/reference/commands/afakt/afakt-worker-list.1.md) shows the worker with this in its `READY` column:

```text
false (NotPolling)
```

## Handling

### What afakt does

Two minutes after the reservation, the server withdraws it, and marks the worker. The mark stays until Temporal reports a later poll of the worker's queue, so an outage of Temporal leaves it in place.

### What to do

Check the worker's connection to Temporal, and restart `afakt-worker` on that computer. The mark goes away by itself after the next poll.

### Not built yet

No scheduler places the instance on another worker.
