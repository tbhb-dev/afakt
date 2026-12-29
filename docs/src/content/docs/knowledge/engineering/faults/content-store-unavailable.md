---
type: Fault
title: NATS can't keep the store for workload content
description: The server starts even when it can't open or create the AFAKT_CONTENT bucket in JetStream.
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
    names: [EnsureStreams, Report, streamError]
  - file: internal/bootstrap/server/server.go
    names: [ensureStreams]
---

# NATS can't keep the store for workload content

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 2 | 2 | Reproduced | Real service |

JetStream answers, but the server can't open or create the `AFAKT_CONTENT` bucket with the settings that workloads need.

## Effect

Even without the bucket, the server starts and can use the stream for external events. Neither `/healthz` nor `/readyz` checks the bucket. An upload of a workload's input then fails with `content-store-unavailable` or `content-store-full`, and everything that the server has confirmed stays. No workload on the server uses the content yet, so severity is 1.

## Cause

- **The bucket keeps its data in memory, or it's sealed.** The server can't switch it to files. At `b1f88c08a`, the tests above reproduced both with NATS 2.15.3.
- **NATS has no room for the bucket.** afakt first requests three copies. It asks for one only after NATS answers that it runs alone. NATS checks an account's storage limit before that, and the limit needs room for three copies, although one server then keeps one. With the stream for events, that's 1,600 MiB. One NATS 2.15.3 server refused the bucket at an account limit of 1,536 MiB and took it at 1,600 MiB. A server with only `max_file_store` of 600 MiB, and no limit on the account, took it too. A cluster counts each of the three copies against the limit, about 1,728 MiB in all. That comes from reading the code of NATS.
- **The account may have no more streams.** The bucket is a stream. Reproduced with an account that may have one.
- **The account lacks a right for the bucket, or NATS doesn't answer.** Both look the same, [as for the stream](event-stream-unavailable.md#cause). Reproduced for a right that was missing to create the bucket.

The trials for room and rights, and for the number of streams, used the code of `df136f820` with the bucket's current name. Probability is 2, a guess.

## Prevention

Give the server's account the rights to read, create, and update the bucket. If the account has a storage limit, set it to 1,600 MiB or more for one NATS server, and higher for a cluster. Allow two streams, one of them for the events.

## Detection

The server logs `the server can't store workload content: check the AFAKT_CONTENT bucket and its JetStream permissions and storage, then restart the server` and reports `content-store-unavailable`. The `error` of the first entry gives the reason:

- **A bucket in memory:** `AFAKT_CONTENT Storage must be file`.
- **A sealed bucket,** which takes no writes: `AFAKT_CONTENT is sealed`.
- **A refusal by NATS:** `NATS request failed`, after the step, such as `create AFAKT_CONTENT: NATS request failed`, with the error code from NATS. Code 10047 means too little storage, and code 10027 that the account is at its limit of streams, but the log leaves out the description that NATS sends with them. From reading the code, a failure to open the bucket or to change it has the same form.
- **No answer:** `context deadline exceeded`, such as in `open AFAKT_CONTENT: context deadline exceeded` or `create AFAKT_CONTENT: context deadline exceeded`.

## Handling

### What afakt does

The server leaves a sealed bucket or one in memory alone. It keeps the number of copies when it corrects the size limit, expiry, or what happens when the bucket fills. It checks the result. It can't grant itself rights or replace a bucket without risking its contents.

### What to do

1. Check the account's rights, its limits, and free space, as under Prevention. For a sealed bucket or one in memory, have the NATS administrator preserve its contents and replace it with a writable bucket that uses files.
2. [Prepare for a restart and restart the server](event-stream-unavailable.md#what-to-do). Check the log for another refusal.

### Not built yet

Nobody has decided whether the server should try again without a restart.
