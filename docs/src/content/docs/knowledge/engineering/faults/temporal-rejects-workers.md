---
type: Fault
title: Temporal turns the server's workers away
description: A separate Temporal service refuses the workers, they stop, and the server runs on without them.
x-afakt-id: 01mafp26thenzt2xkm1ej4h9t8
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/bootstrap/server/agents.go
    names: [registerAgents]
  - file: internal/bootstrap/server/temporal.go
    names: [startTemporal]
  - file: internal/bootstrap/server/run.go
    names: [serviceChecks]
---

# Temporal turns the server's workers away

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Ignore | Medium | 3 | 3 | 5 | Reproduced | No |

The server runs two Temporal workers in its own process, which pick up jobs. A separate Temporal service can refuse them, such as when their namespace doesn't exist anymore.

## Effect

Jobs that need the server wait forever. No afakt command starts such a job yet. Severity is 3 because the workers don't run again until a person restarts the server.

## Cause

Someone deleted the Temporal namespace, or Temporal no longer accepts this version of the library. Reproduced by deleting the namespace. The workers stopped after about three minutes. The occurrence score is a guess, because nobody has counted.

## Prevention

If Temporal is only down for a while, the library keeps trying and the workers go on. That part comes from reading the code.

## Detection

None from afakt. `/readyz` still answered 200 with `"temporal":true`. The library writes an error to standard output as plain text.

## Handling

### What afakt does

Nothing.

### What to do

Restore the namespace, then restart the server.

### Not built yet

Nobody has decided whether the server should stop, or start its workers again.
