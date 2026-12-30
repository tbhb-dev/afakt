---
type: Fault
title: A workload runs past its limit because its worker hangs
description: Only the named worker ends a workload from the server at its deadline or time to live, so a hung worker lets it run on.
x-afakt-id: 01mb35j7cae7bbg99andtzgqsh
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T09:47:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/workerreport/limits_internal_test.go#TestLimits"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/starts.go
    names: [limit, halt]
---

# A workload runs past its limit because its worker hangs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 3 | 2 | 6, critical | Read in code | Stand in |

A named worker hangs while it runs a workload from the server, and the workload's deadline or time to live passes. Nobody can create such a workload yet.

## Effect

The command goes on, and keeps its room, until the worker looks again or ends. Severity is 3 because the limit is what a person counts on to end a command that doesn't end by itself.

## Cause

A worker that's stopped or stuck while its supervisor runs on. A worker that ends takes its workloads with it, so this needs a worker that stays. Probability is 2, a guess.

## Prevention

None. The supervisor doesn't watch the limits.

## Detection

None. The worker's log stops.

## Handling

### What afakt does

A worker that goes on again ends each start whose time is over.

### What to do

Stop the worker's program. Its workloads end with it, and their files stay.

### Not built yet

afakt doesn't meet this yet: the supervisor has to end the workload at its limit by itself, also without its worker.
