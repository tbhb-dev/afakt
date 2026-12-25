---
type: Fault
title: The server process crashes
description: The server's process ends, and the API and the jobs end with it.
x-afakt-id: 01mafp26z0e48s4ypf8qzfcx8m
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: panic
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [socket-left-behind.md, restart-during-create.md, server-away-during-request.md, secret-create-interrupted.md]
x-afakt-code:
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/nats/bus.go
    names: [Start]
---

# The server process crashes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Panic | 2 | 2 | 4 | Reproduced | No |

By default, one process runs the API, the built-in Temporal, the message bus, and the database. If one of them crashes, the others stop too.

## Effect

No API and no jobs until the server starts again. Once agents run, their [model requests fail](server-away-during-request.md) too. The built-in Temporal keeps its jobs in memory and loses them. On a Mac, the built-in database is on disk. On Linux and Windows it's in memory too, unless you set `AFAKT_STORAGE_ASSETS` or, on Linux, `storage.assets` or `STATE_DIRECTORY`. None of the commands in afakt store anything there yet. Only a [request that creates a secret](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) does. It works only on a Mac for now, and only with the database on disk, so a crash doesn't lose the secrets that the server has already created. It can [interrupt a new one](secret-create-interrupted.md). Severity is 2.

## Cause

A bug in afakt or in one of the libraries, or the system ending the process to free memory. Closing the terminal while the server starts ends it at once too, because it handles the hangup signal only while it listens. From then on, it [finishes its requests first](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description). The built-in Temporal comes from the test tools of Temporal, which end the process on errors that they don't expect. Nobody has seen a running server crash by itself, so probability is a guess.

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
