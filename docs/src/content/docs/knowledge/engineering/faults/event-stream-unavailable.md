---
type: Fault
title: NATS can't keep the stream for external events
description: The server can't set up the stream at its start, and refuses webhooks with 503 until a restart.
x-afakt-id: 01maz6z6n4fmktcfzatpa8dsf2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T20:45:34Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: internal/bootstrap/server/server_internal_test.go#TestServerStartsWithoutStream
    shows: real-service
  - test: internal/adapter/outbound/nats/streams_internal_test.go#TestEventUnavailable
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/nats/streams.go
    names: [EnsureStreams, Report, ensureExternal, streamError]
  - file: internal/bootstrap/server/server.go
    names: [ensureStreams, natsFolder]
  - file: internal/adapter/outbound/nats/external.go
    names: [PublishExternal]
  - file: internal/adapter/inbound/webhook/github.go
    names: [GitHub]
  - file: internal/platform/events/nats/streams.go
    names: [EnableStreams, EnsureStream, StreamError]
  - file: internal/platform/events/relay/relay.go
    names: [SetUpStream]
  - file: internal/modules/github/internal/adapters/nats/nats.go
    names: [SetUp, Publish]
  - file: internal/modules/github/afaktserver/module.go
    names: [Start, setUpStream]
  - file: internal/modules/github/internal/adapters/webhook/receiver.go
    names: [Receiver, accept]
---

# NATS can't keep the stream for external events

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service |

At its start, the server creates the stream `AFAKT_EXTERNAL_EVENTS` in NATS, or brings its settings up to date. NATS can refuse that, or not answer.

## Effect

The server starts, does its other work, and answers 200 on `/readyz`. A server that never had the stream has no place for events from outside until a later start creates it. It answers each signed `pull_request` webhook with 503, and GitHub doesn't send that one again by itself. Somebody can [ask GitHub for it again](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks) within three days. An update can fail too. The stream from an earlier start then stays, with its old settings.

Severity is 2, because webhooks stop becoming events until a person acts. afakt doesn't read the events yet, so people keep their work and results. With the first reader, the scores need another look.

## Cause

- **The built-in NATS can't use its folder,** `nats/` in the server's folder, such as when it's a file or the server's user can't write to it. Reproduced with a file in its place.
- **A NATS server outside has no JetStream.** Reproduced with nats-server 2.15.3.
- **A NATS server outside refuses the stream.** A stream of that name that keeps its data in memory can't switch to files. An account with a storage limit under 192 MiB has no room for the three copies that afakt first requests, [as for the store](content-store-unavailable.md#cause). The test above reproduces the stream in memory, and a trial reproduced the limit.
- **The account lacks a right for the stream.** NATS doesn't answer the request, and that looks like silence. Reproduced with a right that was missing to read the stream.
- **A NATS server outside accepts the connection, but answers no request.** Reproduced with a stand-in that completes the NATS handshake and then answers only pings. A server that doesn't send even its first line fails the connection itself, and afakt's server [doesn't start](service-down-at-start.md).

The first two reproductions ran a real `afakt-server` on Linux, built from the code of `184ca90ee`. The later ones used the code of `df136f820` with the current name of the store, and NATS 2.15.3. Nobody has seen this in ordinary use, so probability is 2, a guess.

## Prevention

A NATS server outside needs JetStream, and an account that may read, create, and update the stream. A storage limit on that account has to leave room [for the store too](content-store-unavailable.md#prevention).

## Detection

The server logs `the stream for external events isn't set up: webhooks may not become events until you repair the cause and restart the server`, and reports the fault `event-stream-unavailable`. The `error` of the first entry gives the reason:

- **The folder of the built-in NATS:** `turn on JetStream in`, followed by the folder and a reason such as `storage directory is not a directory`.
- **A NATS server without JetStream:** `no responders available for request`.
- **A NATS server that doesn't answer, or a missing right:** `context deadline exceeded`, such as in `read AFAKT_EXTERNAL_EVENTS: context deadline exceeded`.
- **A refusal by NATS:** `NATS request failed`, after the step, such as `create AFAKT_EXTERNAL_EVENTS: NATS request failed` or `update AFAKT_EXTERNAL_EVENTS: NATS request failed`, with the error code from NATS. Code 10047 means too little storage, and code 10052 settings that the existing stream can't take, but the log leaves out the description that NATS sends with them. Any other failure of a request has the same words without a code. That comes from reading the code.

## Handling

### What afakt does

It logs the error and runs without trying again. For each signed `pull_request` webhook, it logs `can't publish the event of a webhook`, with the delivery ID and an `error` such as `publish to AFAKT_EXTERNAL_EVENTS: no response from stream`. If JetStream itself is off, this one report covers both the stream and the [store for workload content](content-store-unavailable.md). Otherwise the server still tries to open the store. If NATS answers no request while the server starts, although the connection itself works, the server waits five seconds for the stream and another five for the store before it goes on. Both messages are then in the log. The start takes about 10 seconds longer. `/readyz` can still show `"nats":true`, because it only pings NATS. It never asks for more copies of a stream that exists.

### What to do

If the built-in NATS can't sync a message to disk, it refuses later messages in that stream even after you repair the disk, so restart the server as follows.

1. Repair what the `error` names. For the built-in NATS, `nats` in the server's folder has to be a folder that the server's user can write to. Deleting it also deletes its events and the store for workload content, so stop the server before you delete it. For a NATS server outside, turn on JetStream, and give the server's account the rights and the storage.
2. Before you restart the server, read the agent results that you need. A restart breaks off open model answers. With the built-in Temporal, it can also end the launches that run. For that reason, first [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Without a folder for data, the restart loses [all launches of the built-in Temporal and their results](agent-result-lost.md).
3. Restart the server. If it logs the message again, the cause is still there. With the built-in Temporal, follow [the steps after a restart](agent-result-lost.md#what-to-do).

### Not built yet

Nobody has decided whether the server should [try again without a restart](https://github.com/tbhb-dev/afakt/issues/2520), or whether `/readyz` should show this.
