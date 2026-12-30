---
type: Fault
title: The server doesn't know a workload that a worker runs
description: A named worker reports a start that the server doesn't have, or that it has ended, while its machine still runs.
x-afakt-id: 01mb2vzen9f2jbkpa2k9zfk6xh
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T08:35:00Z"
x-afakt-fault-step: report
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/workerreport/stops_internal_test.go#TestUnknownStop"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/starts.go
    names: [heed]
---

# The server doesn't know a workload that a worker runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 3 | 2 | 6, critical | Read in code | Stand in |

An answer to a report has a stop for each start that the server doesn't know. Nobody can create such a workload yet.

## Effect

The machine keeps running and keeps its memory. The server holds back new work of this kind from the worker for as long as the report lists it. Severity is 3 because somebody has to end it by hand.

## Cause

A database that somebody restored from a backup or replaced, or a start that the server ended by itself. Probability is 2, a guess.

## Prevention

None.

## Detection

None. The server doesn't show the start, while the worker's folder of the workload has a supervisor that runs, and the worker doesn't log it.

## Handling

### What afakt does

A start that hasn't booted never boots. A machine that runs stays until its command ends or a limit of its time is over.

### What to do

1. Stop the worker's program. Its workloads end with it, and their files stay.
2. Start it again.

### Not built yet

afakt doesn't meet this yet: the worker has to remove only that virtual machine when the server says so.
