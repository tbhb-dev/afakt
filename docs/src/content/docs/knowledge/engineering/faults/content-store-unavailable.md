---
type: Fault
title: NATS can't keep the store for workload content
description: The server starts even when it can't open or create the CONTENT bucket in JetStream.
x-afakt-id: 01mb0nmq8qfan8xfgfh9k5b8a2
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-29T10:33:00Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: internal/bootstrap/server/server_internal_test.go#TestServerStartsWithoutContent
    shows: real-service
  - test: internal/adapter/outbound/nats/streams_internal_test.go#TestContentUnavailable
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/nats/content.go
    names: [ensureContent, createContent]
  - file: internal/adapter/outbound/nats/streams.go
    names: [EnsureStreams, Report]
  - file: internal/bootstrap/server/server.go
    names: [ensureStreams]
---

# NATS can't keep the store for workload content

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 2 | 2 | Reproduced | Real service |

JetStream answers, but the server can't open or create the `CONTENT` bucket with the settings that workloads need.

## Effect

Even without the bucket, the server starts and can use the stream for external events. Neither `/healthz` nor `/readyz` checks the bucket. Because workloads don't use it yet, severity is 1.

## Cause

A bucket that keeps its data in memory can't switch to files. At `b1f88c08a`, the tests above reproduced this and a sealed bucket with NATS 2.15.3. From reading the code, a lack of rights or storage, or no answer within five seconds can also cause this fault. Probability is 2, a guess.

## Prevention

Give the server's account the rights to read, create, and update the bucket. Allow 512 MiB of file storage per copy.

## Detection

The server logs `the server can't store workload content: check the CONTENT bucket and its JetStream permissions and storage, then restart the server` and reports `content-store-unavailable`. The error `CONTENT Storage must be file` means the bucket uses memory.

## Handling

### What afakt does

The server leaves a sealed bucket or one in memory alone. It keeps the number of copies when it corrects the size limit, expiry, or what happens when the bucket fills. It checks the result. It can't grant itself rights or replace a bucket without risking its contents.

### What to do

1. Check the account's rights and free space. For a sealed bucket or one in memory, have the NATS administrator preserve its contents and replace it with a writable bucket that uses files.
2. [Prepare for a restart and restart the server](event-stream-unavailable.md#what-to-do). Check the log for another refusal.

### Not built yet

Nobody has decided whether the server should try again without a restart.
