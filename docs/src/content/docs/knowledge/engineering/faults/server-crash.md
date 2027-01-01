---
type: Fault
title: The server process crashes
description: The server's process ends, and the API and the built-in services end with it.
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
  - test: "internal/adapter/outbound/temporalserver/restart_test.go#TestRestart"
    shows: stand-in
  - test: "internal/bootstrap/worker/worker_internal_test.go#TestServerKilled"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [socket-left-behind.md, restart-during-create.md, server-away-during-request.md, secret-create-interrupted.md, agent-result-lost.md, remote-worker-unavailable.md]
x-afakt-code:
  - file: internal/bootstrap/server/server.go
    names: [runServer]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/nats/bus.go
    names: [Start]
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [Run, load]
  - file: internal/app/agent/repositories.go
    names: [Repositories]
  - file: internal/app/workload/content/sweep.go
    names: [Sweep]
  - file: cmd/afakt-server-next/run.go
    names: [serve, start]
  - file: internal/platform/temporalserver/server.go
    names: [Start]
  - file: internal/platform/events/nats/bus.go
    names: [Start]
  - file: internal/modules/workloads/internal/app/content_sweep.go
    names: [Sweep]
  - file: internal/modules/workloads/internal/app/workload_repository_bundles.go
    names: [NewRepositories]
---

# The server process crashes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Panic | 4 | 2 | 8, critical | Reproduced | Real service, Stand in |

By default, one process runs the API, the built-in Temporal, the message bus, and the database. If one of them crashes, the others stop too.

## Effect

No API and no new agent launches until the server starts again. The [model requests of running agents](server-away-during-request.md) fail too. If the server is away for too long, an agent gives up, and afakt removes the workload of its launch with the files. With the built-in Temporal, a running launch [ends as `lost`](remote-worker-unavailable.md#cause) sooner, after some seconds without the server. Severity is 4, because people lose that work.

**With a folder for data,** the built-in Temporal keeps the history of the launches there. After a `SIGKILL` and a new start with the same folder, the server still has its launches and their results, and Temporal has the same address and namespace. A test shows this on Linux, with a worker that keeps running. The worker connects again by itself. Without such a folder, a crash [loses all launches and their results](agent-result-lost.md). With a separate Temporal service, as in the Docker deployment, the launches stay.

Each restart, also after a normal stop and with any Temporal, loses the repositories of the queued launches, because the server keeps only in memory which repository belongs to each one. The commit isn't lost with it, because it's in the input of the launch's workflow in Temporal. When a worker takes such a launch, it fails with `repository-unavailable` before its agent starts. This comes from reading the code.

With a folder for data, the built-in NATS keeps the messages it confirmed before the crash. Without one, it leaves its temporary folder behind, as `afakt-nats-` and a number. An input or a part of output that the server had confirmed is still there after the restart. A write that the crash cut off counts for nothing, because its record doesn't say `available`. The next sweep deletes it once five minutes have passed, and any bytes without a record after an hour. In the design, a worker then sends its part again. Today's workers don't send output yet.

Saved secrets and LLM profiles stay. A server [saves a secret](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) on a Mac with a database on disk, and anywhere with a [key file](../architecture/secrets/stores.md#linux-server).

A crash while the server renews a sign-in can [end that sign-in](sign-in-not-renewed.md), because the replacement may exist only in a temporary folder that the next start deletes. A crash can [interrupt the creation of a secret](secret-create-interrupted.md).

## Cause

A bug in afakt or in one of the libraries, or the system ending the process to free memory. Closing the terminal while the server starts ends it at once too, because it handles the hangup signal only while it listens. From then on, it [finishes its requests first](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description).

At `00763aa28`, a test killed the server's own code, and [the model requests failed](server-away-during-request.md). A test in the repository kills the real server while a stand-in for an agent runs, and starts it again at once. All launches from before keep their results or get one. At `3d2074c6e`, a restart of the real server lost [the result of a finished launch](agent-result-lost.md), because the built-in Temporal had its history only in memory then. No trial used a bug. Nobody has seen a running server crash by itself, so probability is 2. That's a guess.

## Prevention

A bug while answering an HTTP request ends only that request. A crash anywhere else ends the server.

## Detection

The server prints a Go crash report, which starts with `panic:` or `fatal error:`. If the system or a closed terminal ended it, there's no report. A request to `/readyz` fails.

A command that needs the server fails with `server-unreachable: No afakt server answers on this computer`. A local workload command that starts a workload from [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image) needs it too, and shows the image's name before `No afakt server answers on this computer`. A [named worker](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) gets that image from its Mac's cache. From reading the code, it needs the server to download a launch's repository. Its reports fail while the server is away. It logs `worker report failed` with the reason, once for each new reason, and goes on running. If the crash comes while it waits for an answer, the error is `server-stopped`, with `The afakt server stopped before it answered`. A command that creates an LLM profile can say one of these instead, or as well:

- `the server may have saved the token as`, or `the server may have saved the sign-in as` for agy, with the name of the secret
- `and may have saved the LLM profile`, with the name of the profile
- `exists now, but the server didn't say whether it's ready`, after the name of the profile

## Handling

### What afakt does

The process ends with a Go crash report. afakt doesn't start it again. In the Docker deployment, Docker does.

A named worker tries its report again every ten seconds. Once you've started the server again, the worker logs `server acknowledged worker report` without any restart of its own.

### What to do

1. Outside the Docker deployment, start the server again.
2. If a command failed with `server-stopped`, do what its message says.
3. If the server uses the built-in Temporal, follow [the steps after a restart](agent-result-lost.md#what-to-do) for its launches and workers. With a folder for data, leave the workers running, unless Temporal has a new address. A restart of a worker ends the launch that it runs, and deletes its files.

### Not built yet

The plan is that the system restarts the server everywhere, and an alarm from outside the server when it's down.
