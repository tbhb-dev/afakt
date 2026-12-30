---
type: Fault
title: A worker stops reporting while it holds a start
description: The server takes back an unclaimed reservation after 30 seconds, and keeps the room of a claimed start.
x-afakt-id: 01mb1yqw5qeh3tgyyqjw30hjjy
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T22:30:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestStore"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/workers/watch.go
    names: [Watch]
  - file: internal/adapter/outbound/store/records/stale.go
    names: [WithdrawStale, judge, act]
  - file: internal/domain/worker/stale.go
    names: [Judge]
---

# A worker stops reporting while it holds a start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 2 | 2 | 4 | Reproduced | Stand in |

A worker has a reservation or a claimed start, and the server doesn't get its reports anymore. No route creates or reserves a start yet, and no worker claims one.

## Effect

Before the claim, the start waits again, before any command has run. After the claim, the start keeps its room for as long as the worker doesn't report. Severity is 2, because it costs time and no work.

## Cause

The worker's computer is off or asleep, its program has stopped, or the connection to the server is down. Probability is 2, a guess.

## Prevention

Keep the worker's computer awake and connected while it has work.

## Detection

None from the server's log. [`afakt worker list`](../../../manual/reference/commands/afakt/afakt-worker-list.1.md) shows the worker as `unknown` after 30 seconds. `GET` on a start that the worker has claimed shows `unreachable` after a minute, and a start whose reservation the server took back shows as `waiting`.

## Handling

### What afakt does

Every five seconds, the server with the database lock looks at the reservations that nobody has claimed. It withdraws one whose worker hasn't reported for 30 seconds, which frees the room. That doesn't count against the start. After a restart of the server, each worker first gets 30 seconds. Once the worker reports again, the answer tells it to stop that preparation. A claim with the old reservation gets `claim-not-accepted`.

### What to do

Start by checking the worker's computer and restarting `afakt-worker` on it. For a computer that's lost, there's [`afakt worker remove NAME --force`](../../../manual/reference/commands/afakt/afakt-worker-remove.1.md). Each of its workloads is then `lost`.

### Not built yet

No scheduler puts a withdrawn start back on the list, and no command ends one unreachable workload.
