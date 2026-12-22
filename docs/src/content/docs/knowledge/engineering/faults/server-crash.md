---
type: Fault
title: The server process crashes
description: The server's process ends, and the API, the jobs, and the workers end with it.
x-afakt-id: 01mafp26z0e48s4ypf8qzfcx8m
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: panic
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-relations:
  can-cause: [socket-left-behind.md, migration-interrupted.md, restart-during-create.md]
x-afakt-code:
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/nats/bus.go
    names: [Start]
---

# The server process crashes

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Panic | Medium | 3 | 3 | 5 | Assumed | No |

By default, one process runs the API, the built-in Temporal, the message bus, the database, and the workers. If one of them crashes, the others stop too.

## Effect

No API and no jobs until the server starts again. The built-in Temporal keeps its jobs in memory and loses them. The database is in memory too, unless you set `AFAKT_VM_ASSETS`. No afakt command stores anything there yet. Severity is 3.

## Cause

A bug in afakt or in one of the libraries, or the system ending the process to free memory. The built-in Temporal comes from the test tools of Temporal, which end the process on errors that they don't expect. Nobody has seen a running server crash, so occurrence is a guess.

## Prevention

A bug while answering an HTTP request ends only that request. A crash anywhere else ends the server.

## Detection

None from afakt. A request to `/readyz` fails.

## Handling

### What afakt does

The process ends with a Go crash report. afakt doesn't start it again. In the Docker deployment, Docker does.

### What to do

On a Mac, start the server again.

### Not built yet

The plan is that the system restarts the server everywhere, and an alarm from outside the server when it's down.
