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
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: panic
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/nats/streams_internal_test.go#TestStreamSurvivesCrash"
    shows: real-service
  - test: "internal/cmd/afakt/llm/profile/create/create_test.go#TestAfterCreate"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [socket-left-behind.md, restart-during-create.md, server-away-during-request.md, secret-create-interrupted.md, agent-result-lost.md]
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
| [Server](../../../../../systems/server.yaml) | Panic | 4 | 2 | 8, critical | Reproduced | Real service, Stand in |

By default, one process runs the API, the built-in Temporal, the message bus, and the database. If one of them crashes, the others stop too.

## Effect

No API and no new agent launches until the server starts again. The [model requests of running agents](server-away-during-request.md) fail too. The built-in Temporal keeps its history in the server's folder for data. A server without such a folder has it only in memory, and a crash [loses its agent launches and their results](agent-result-lost.md). Severity is 4 because people then lose that work. With a separate Temporal service, as in the Docker deployment, the launches stay.

With a folder for data, the built-in NATS keeps the messages it confirmed before the crash. Without one, it leaves its temporary folder behind, as `afakt-nats-` and a number.

Saved secrets and LLM profiles stay. A server [saves a secret](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) only on a Mac with a database on disk, and a profile needs a secret. A crash can [interrupt the creation of a secret](secret-create-interrupted.md).

## Cause

A bug in afakt or in one of the libraries, or the system ending the process to free memory. Closing the terminal while the server starts ends it at once too, because it handles the hangup signal only while it listens. From then on, it [finishes its requests first](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description). The built-in Temporal comes from the test tools of Temporal, which end the process on errors that they don't expect.

At `00763aa28`, a test killed the server's own code, and [the model requests failed](server-away-during-request.md). At `3d2074c6e`, a restart of the real server lost [the result of a finished launch](agent-result-lost.md). No trial used a bug. Nobody has seen a running server crash by itself, so probability is 2. That's a guess.

## Prevention

A bug while answering an HTTP request ends only that request. A crash anywhere else ends the server.

## Detection

The server prints a Go crash report, which starts with `panic:` or `fatal error:`. If the system or a closed terminal ended it, there's no report. A request to `/readyz` fails.

A command that needs the server fails with `server-unreachable: No afakt server answers on this computer`. A start from [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image) needs it too, and shows the image's name before `No afakt server answers on this computer`. A [named worker](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) reads only its Mac's cache, and doesn't call the server. If the crash comes while it waits for an answer, the error is `server-stopped`, with `The afakt server stopped before it answered`. A command that creates an LLM profile can say one of these instead, or as well:

- `the server may have saved the token as`, or `the server may have saved the sign-in as` for agy, with the name of the secret
- `and may have saved the LLM profile`, with the name of the profile
- `exists now, but the server didn't say whether it's ready`, after the name of the profile

## Handling

### What afakt does

The process ends with a Go crash report. afakt doesn't start it again. In the Docker deployment, Docker does.

### What to do

1. Outside the Docker deployment, start the server again.
2. If a command failed with `server-stopped`, do what its message says.
3. If the server uses the built-in Temporal, it no longer has the earlier launches. [Restart the workers and repeat the runs](agent-result-lost.md#what-to-do) that you still want.

### Not built yet

The plan is that the system restarts the server everywhere, and an alarm from outside the server when it's down.
