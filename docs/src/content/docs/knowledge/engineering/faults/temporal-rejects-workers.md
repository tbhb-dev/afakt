---
type: Fault
title: Temporal turns the server's workers away
description: A separate Temporal service refuses the server's worker, which stops, and the server runs on without it.
x-afakt-id: 01mafp26thenzt2xkm1ej4h9t8
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/server/agents.go
    names: [registerAgents]
  - file: internal/bootstrap/server/temporal.go
    names: [startTemporal]
  - file: internal/bootstrap/server/run.go
    names: [serviceChecks]
---

# Temporal turns the server's workers away

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | No |

The server runs one Temporal worker in its own process, which picks up jobs. A separate Temporal service can refuse it, such as when its namespace doesn't exist anymore.

## Effect

Jobs that need the server wait forever. No afakt command starts such a job yet. Severity is 2 because the worker doesn't run again until a person restarts the server.

## Cause

Someone deleted the Temporal namespace, or Temporal no longer accepts this version of the library. Reproduced by deleting the namespace. The workers stopped after about three minutes. The probability is a guess, because nobody has counted.

## Prevention

If Temporal is only down for a while, the library keeps trying and the worker goes on. That part comes from reading the code.

## Detection

None from afakt. `/readyz` still answered 200 with `"temporal":true`. The library writes an error to standard output as plain text.

## Handling

### What afakt does

Nothing.

### What to do

Restore the namespace, then restart the server.

### Not built yet

Nobody has decided whether the server should stop, or start its worker again.
