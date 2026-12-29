---
type: Fault
title: A worker's name is in use
description: The server refuses the reports of a worker whose name another worker has.
x-afakt-id: 01mb1g6exwfphvjr1nbdjmqxb6
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T18:00:00Z"
x-afakt-fault-step: report
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/server/workers_internal_test.go#TestRemovedWorkerReport"
    shows: stand-in
  - test: "test/e2e/afakt/workers_test.go#TestWorkerRemove"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/supervisorlink/report.go
    names: [answerReport]
  - file: internal/app/workerreport/workerreport.go
    names: [note, renew]
  - file: internal/adapter/outbound/store/records/worker.go
    names: [SaveWorkerReport, RemoveWorker]
---

# A worker's name is in use

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service, Stand in |

No two workers have the same name. The server refuses a report that would give a worker the name of another one.

## Effect

A new worker doesn't show in [`afakt worker list`](../../../manual/reference/commands/afakt/afakt-worker-list.1.md), or a renamed one keeps its old name there. Severity is 2, because nothing is lost.

## Cause

- Two computers got the same `--name`.
- A computer is gone for good, or lost its state folder, and its worker's record still has the name. A record stays until somebody removes it, also when the worker never reports again.

Probability is 2, a guess.

## Prevention

Give each computer a name of its own.

## Detection

The worker logs a warning:

```text
another worker has this name. Restart with a different --name, or if that worker is gone for good, run: afakt worker remove NAME
```

The server logs `refused worker report` with the code `name-in-use` and the worker's ID.

## Handling

### What afakt does

The server changes neither record. The worker keeps reporting every ten seconds. Its launches, health checks, and polling go on.

### What to do

Look at [`afakt worker list`](../../../manual/reference/commands/afakt/afakt-worker-list.1.md). If the worker with that name is gone, run [`afakt worker remove NAME`](../../../manual/reference/commands/afakt/afakt-worker-remove.1.md). The waiting worker's next report then takes the name. If both computers are in use, start one with another `--name`.

A removed worker that still runs registers again with a new ID. If another worker has taken its name by then, it gets this refusal.

### Not built yet

Nothing tells the server's user that it refuses a worker.
