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
x-afakt-tests:
  - test: "internal/cmd/afakt/llm/profile/create/create_test.go#TestAfterCreate"
    shows: stand-in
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
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [Run, load]
---

# The server process crashes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Panic | 2 | 2 | 4 | Reproduced | Stand in |

By default, one process runs the API, the built-in Temporal, the message bus, and the database. If one of them crashes, the others stop too.

## Effect

No API and no jobs until the server starts again. Once supervisors start the proxy for model requests, [those requests fail](server-away-during-request.md) too. None does that yet. The built-in Temporal keeps its jobs in memory and loses them. On a Mac, the built-in database is on disk. On Linux and Windows it's in memory too, unless you set `AFAKT_STORAGE_ASSETS` or, on Linux, `storage.assets` or `STATE_DIRECTORY`. It stores the records of secrets from [`POST /api/v1/secrets`](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description), and what [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) makes. A secret needs a Mac and a database on disk for now, and a profile needs a secret, so a crash doesn't lose either. It can [interrupt the creation of a secret](secret-create-interrupted.md). Severity is 2.

## Cause

A bug in afakt or in one of the libraries, or the system ending the process to free memory. Closing the terminal while the server starts ends it at once too, because it handles the hangup signal only while it listens. From then on, it [finishes its requests first](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description). The built-in Temporal comes from the test tools of Temporal, which end the process on errors that they don't expect. Nobody has seen a running server crash by itself, so probability is a guess.

## Prevention

A bug while answering an HTTP request ends only that request. A crash anywhere else ends the server.

## Detection

The server prints a Go crash report, which starts with `panic:` or `fatal error:`. If the system or a closed terminal ended it, there's no report. A request to `/readyz` fails.

`afakt llm profile create` fails with `server-unreachable: No afakt server answers on this computer`, and so does a start from [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image), with the image's name in front. The same goes for each launch of a [named worker](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker), which asks the server on its own Mac. If the crash comes while it waits for an answer, the error is `server-stopped`, with one of these messages:

- `The afakt server stopped before it answered`
- `the server may have saved the token as`, with the name of the secret
- `exists now, but the server didn't say whether it's ready`, after the name of the profile

## Handling

### What afakt does

The process ends with a Go crash report. afakt doesn't start it again. In the Docker deployment, Docker does.

### What to do

On a Mac, start the server again. If a command had failed with `server-stopped`, do what its message says.

### Not built yet

The plan is that the system restarts the server everywhere, and an alarm from outside the server when it's down.
