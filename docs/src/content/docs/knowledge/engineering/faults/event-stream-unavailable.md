---
type: Fault
title: NATS can't keep the stream for external events
description: The server can't set up the stream at its start, and runs without it until a restart.
x-afakt-id: 01maz6z6n4fmktcfzatpa8dsf2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T20:45:34Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: internal/bootstrap/server/server_internal_test.go#TestServerStartsWithoutStream
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/nats/streams.go
    names: [EnsureStreams, Report]
  - file: internal/bootstrap/server/server.go
    names: [ensureStreams, natsFolder]
---

# NATS can't keep the stream for external events

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 2 | 2 | Reproduced | Real service |

At its start, the server creates the stream `AFAKT_EXTERNAL_EVENTS` in NATS, or brings its settings up to date. NATS can refuse that, or not answer.

## Effect

The server starts, does its other work, and answers 200 on `/readyz`. Severity is 1, because afakt doesn't publish to the stream yet, so nobody loses an event today. That changes with the webhook receiver. A server that never had the stream has no place for events from outside, such as webhooks from GitHub, until a later start creates it. An update can fail too. The stream from an earlier start then stays, with its old settings.

## Cause

- **The built-in NATS can't use its folder,** `nats/` in the server's folder, such as when it's a file or the server's user can't write to it. Reproduced with a file in its place.
- **A NATS server outside has no JetStream.** Reproduced with nats-server 2.15.3.
- **A NATS server outside refuses the stream,** because the server's account lacks JetStream, the rights for it, or enough storage. This comes from reading the code.
- **A NATS server outside doesn't answer within five seconds.** This comes from reading the code.

Both reproductions ran a real `afakt-server` on Linux, built from the code of `184ca90ee`. Nobody has seen this in ordinary use, so probability is 2, a guess.

## Prevention

A NATS server outside needs JetStream, and an account that may create and update the stream.

## Detection

The server logs `the stream for external events isn't set up: webhooks may not become events until you repair the cause and restart the server`, and reports the fault `event-stream-unavailable`. The `error` of the first entry gives the reason:

- **The folder of the built-in NATS:** `turn on JetStream in`, followed by the folder and a reason such as `storage directory is not a directory`.
- **A NATS server without JetStream:** `no responders available for request`.
- **A NATS server that doesn't answer:** `context deadline exceeded`.

## Handling

### What afakt does

It logs the error and runs without trying again. If JetStream itself is off, this one report covers both the stream and the [store for workload content](content-store-unavailable.md). Otherwise the server still tries to open the store. It never asks for more copies of a stream that exists.

### What to do

If the built-in NATS can't sync a message to disk, it refuses later messages in that stream even after you repair the disk, so restart the server as follows.

1. Repair what the `error` names. For the built-in NATS, `nats` in the server's folder has to be a folder that the server's user can write to. Deleting it also deletes its events and the store for workload content. For a NATS server outside, turn on JetStream, and give the server's account the rights and the storage.
2. Before you restart the server, read the agent results that you need. A restart breaks off open model answers. With the built-in Temporal, it can also end the launches that run, and the workers have to restart too. Before that, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Without a folder for data, the restart loses [all launches of the built-in Temporal and their results](agent-result-lost.md).
3. Restart the server. If it logs the message again, the cause is still there. With the built-in Temporal, [restart the workers](agent-result-lost.md#what-to-do) too.

### Not built yet

Nobody has decided whether the server should try again without a restart, or whether `/readyz` should show this.
