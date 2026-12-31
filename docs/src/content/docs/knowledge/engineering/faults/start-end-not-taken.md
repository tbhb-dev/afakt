---
type: Fault
title: The server doesn't take the end of an instance
description: A named worker sends how an instance of a workload ended, and the server doesn't answer, can't save it, or refuses it.
x-afakt-id: 01mb21xangexhsvc5wvw1841xe
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T23:25:00Z"
x-afakt-fault-step: send-end
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/workerreport/ends_internal_test.go#TestServerAway"
    shows: stand-in
  - test: "internal/app/workerreport/ends_internal_test.go#TestRefused"
    shows: stand-in
  - test: "internal/app/workerreport/ends_internal_test.go#TestEveryEndArrives"
    shows: stand-in
  - test: "internal/adapter/outbound/serverapi/link_internal_test.go#TestStartRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/ends.go
    names: [deliver, send, refused]
  - file: internal/adapter/outbound/serverapi/results.go
    names: [Outcome, End, tell]
---

# The server doesn't take the end of an instance

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 2 | 2 | 4 | Read in code | Stand in |

A named worker tells the server how each [workload from the server](../../../manual/reference/commands/afakt/afakt-workload.1.md#workloads-from-the-server) ended. The server is away, can't save the message, loses its answer, or refuses it. Nobody can create such a workload yet.

## Effect

Until the server has the end, it holds the instance's claim and room. An exit status that hasn't arrived doesn't show anywhere. After a refusal, the server never gets it from this worker. The worker keeps the files. Severity is 2 because work waits without losing anything on disk.

## Cause

The server is down or restarts, its database fails, or the connection to it breaks. It refuses a message if it doesn't know the instance, or if this worker and run don't hold its claim, for example after somebody removed the worker. Probability is 2, a guess.

## Prevention

A worker sends nothing about an instance before the server has saved a report of the worker's current run.

## Detection

The worker's log has `the server didn't take a message about a start`, with the instance's ID and the error, at each try. After a refusal, it has `the server takes nothing about a start, and its files stay` once, with the server's code and the folder. Both lines are the ones on `main`, which calls an instance a start.

## Handling

### What afakt does

It sends the message again after a second, and doubles the pause up to a minute. It starts again after a restart, because it reads what to send from the folders. A message about one instance doesn't wait for another. It leaves an instance out of its reports only once the server has had its last word and the virtual machine is gone. A refusal is that last word, and the worker stores it and stops.

### What to do

1. For a server that's away, start it again, and leave the worker running: it sends the message by itself.
2. After a refusal, read the exit status in the worker's folder, in the file `finished`. The folder also has the start time.

### Not built yet

Nobody has decided how a person sends a refused end again.
