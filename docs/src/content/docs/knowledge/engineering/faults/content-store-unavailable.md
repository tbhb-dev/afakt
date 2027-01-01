---
type: Fault
title: NATS can't keep the store for workload content
description: The server can't open or create the AFAKT_CONTENT bucket in JetStream. afakt server start goes on without it, and afakt-server-next doesn't start.
x-afakt-id: 01mb0nmq8qfan8xfgfh9k5b8a2
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-29T10:33:00Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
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
  - file: internal/modules/workloads/afaktserver/module.go
    names: [NewWithContent]
  - file: internal/platform/events/nats/streams.go
    names: [enableJetStream]
  - file: internal/modules/workloads/internal/adapters/nats/content.go
    names: [Open, ensureContent, createContent]
---

# NATS can't keep the store for workload content

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service |

The server can't open or create the `AFAKT_CONTENT` bucket in JetStream with the settings that workloads need.

## Effect

`afakt server start` and `afakt-server-next` behave differently:

- **`afakt server start`** starts without the bucket, and can use the stream for external events. Neither `/healthz` nor `/readyz` checks the bucket. An upload of a workload's input then fails with `content-store-unavailable` or `content-store-full`, and everything that the server has confirmed stays. No workload on this server uses the content yet.
- **`afakt-server-next`** doesn't start without the bucket. It keeps the input of a run there, from `afakt-next workload run -i`, and the output of workloads. Until it starts, `afakt-next` commands and workers can't use it.

Work stops until a person acts, without any loss, so severity is 2.

## Cause

`afakt-server-next` always uses the NATS server that's built into it, which keeps JetStream in the folder `nats` of its data folder. It doesn't start if it can't turn JetStream on there, or can't open or create the bucket. That comes from reading the code, except for [a folder that JetStream can't use](#detection).

The causes below are those of an external NATS server, which only `afakt server start` can use.

- **The bucket keeps its data in memory, or it's sealed.** The server can't switch it to files. At `b1f88c08a`, the tests above reproduced both with NATS 2.15.3.
- **NATS has no room for the bucket.** afakt first requests three copies. It asks for one only after NATS answers that it runs alone. NATS checks an account's storage limit before that, and the limit needs room for three copies, although one server then keeps one. With the stream for events, that's 1,600 MiB. One NATS 2.15.3 server refused the bucket at an account limit of 1,536 MiB and took it at 1,600 MiB. A server with only `max_file_store` of 600 MiB, and no limit on the account, took it too. A cluster counts each of the three copies against the limit, about 1,728 MiB in all. That comes from reading the code of NATS.
- **The account may have no more streams.** The bucket is a stream. Reproduced with an account that may have one.
- **The account lacks a right for the bucket, or NATS doesn't answer.** Both look the same, [as for the stream](event-stream-unavailable.md#cause). Reproduced for a right that was missing to create the bucket.

The trials for room and rights, and for the number of streams, used the code of `df136f820` with the bucket's current name. Probability is 2, a guess.

## Prevention

`afakt-server-next` doesn't need any setup for NATS. For `afakt server start` with an external NATS server, give the server's account the rights to read, create, and update the bucket. If the account has a storage limit, set it to 1,600 MiB or more for one NATS server, and higher for a cluster. Allow two streams, one of them for the events.

## Detection

`afakt-server-next` exits with status 1, and its error has `open the workload output store: content-store-unavailable` before the reason. At `5e887a311`, with a file in place of the folder `nats/jetstream` in the data folder, it printed this, here with `DIR` for the data folder:

```text
error: failure: register modules: build workloads module: open the workload output store: content-store-unavailable: turn on JetStream in DIR/nats: storage directory is not a directory
```

`afakt server start` logs `the server can't store workload content: check the AFAKT_CONTENT bucket and its JetStream permissions and storage, then restart the server` and reports `content-store-unavailable`. The `error` of the first entry gives the reason:

- **A bucket in memory:** `AFAKT_CONTENT Storage must be file`.
- **A sealed bucket,** which takes no writes: `AFAKT_CONTENT is sealed`.
- **A refusal by NATS:** `NATS request failed`, after the step, such as `create AFAKT_CONTENT: NATS request failed`, with the error code from NATS. Code 10047 means too little storage, and code 10027 that the account is at its limit of streams, but the log leaves out the description that NATS sends with them. From reading the code, a failure to open the bucket or to change it has the same form.
- **No answer:** `context deadline exceeded`, such as in `open AFAKT_CONTENT: context deadline exceeded` or `create AFAKT_CONTENT: context deadline exceeded`.

## Handling

### What afakt does

`afakt-server-next` ends. Either server leaves a sealed bucket or one in memory alone. It keeps the number of copies when it corrects the size limit, expiry, or what happens when the bucket fills. It checks the result. It can't grant itself rights or replace a bucket without risking its contents.

### What to do

For `afakt-server-next`, fix what the error names, such as a full disk or the rights on the data folder, and start it again.

For `afakt server start`:

1. Check the account's rights, its limits, and free space, as under Prevention. For a sealed bucket or one in memory, have the NATS administrator preserve its contents and replace it with a writable bucket that uses files.
2. [Prepare for a restart and restart the server](event-stream-unavailable.md#what-to-do). Check the log for another refusal.

### Not built yet

Nobody has decided whether the server should try again without a restart.
