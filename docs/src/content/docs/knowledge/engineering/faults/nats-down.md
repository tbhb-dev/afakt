---
type: Fault
title: The server loses its connection to NATS
description: The server reconnects after a short outage, but gives up after about two minutes.
x-afakt-id: 01mafp26qkf0jsgxvbetfzv8ce
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:58:53Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: retry
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [service-down-at-start.md, agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/outbound/nats/bus.go
    names: [Connect, Connected]
  - file: internal/adapter/outbound/nats/objects.go
    names: [contentError]
  - file: internal/adapter/outbound/nats/external.go
    names: [PublishExternal]
  - file: internal/app/workload/content/sweep.go
    names: [Sweep]
  - file: internal/bootstrap/server/server.go
    names: [runServer]
  - file: internal/support/health/health.go
    names: [Enable]
  - file: deploy/compose/server/compose.yaml
  - file: deploy/compose/server/update.py
  - file: internal/platform/events/nats/bus.go
    names: [Start, Connect, Connected]
  - file: internal/modules/workloads/internal/adapters/nats/objects.go
    names: [contentError, Put, Get, Remove]
  - file: internal/modules/workloads/internal/adapters/nats/leftovers.go
    names: [RemoveLeftovers]
  - file: internal/modules/workloads/internal/app/content_sweep.go
    names: [Sweep]
  - file: internal/modules/github/internal/adapters/nats/nats.go
    names: [SetUp, Publish]
  - file: internal/platform/health/health.go
    names: [Handler, readyz]
  - file: cmd/afakt-server-next/run.go
    names: [serve, start]
---

# The server loses its connection to NATS

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Retry | 4 | 2 | 8, critical | Reproduced | No |

The server can use a separate NATS server as its message bus. That server can stop, restart, or stop answering.

This page is about a server that's running. While afakt's server starts, a NATS server that it can't connect to [keeps it from starting](service-down-at-start.md). One that completes the connection but answers no request leaves it [without the stream for events](event-stream-unavailable.md) and [the store for workload content](content-store-unavailable.md). The error for a failed request to NATS comes only from those last two steps.

## Effect

`/readyz` answers 503. A signed `pull_request` webhook gets 503 after four seconds at most, and GitHub doesn't send it again by itself. The NATS client may still send its event once NATS is back. The rest of the server still works, except for the [content of workloads](#what-afakt-does). After a long outage, this lasts until something restarts the server. With the built-in Temporal, a restart can end a running agent launch, and without a folder for data it [loses all launches and their results](agent-result-lost.md). Severity is 4, because people lose that work.

In the Docker deployment, an update can make it worse. The updater also installs a newer release on a server that isn't healthy. If NATS is still away, neither the new version nor the old one [can start](service-down-at-start.md), and the server is down until NATS is back. This comes from reading the code.

## Cause

An update of the NATS host, or a network problem. Reproduced by stopping a real NATS server, but nobody recorded the commit. How often it happens is a guess.

## Prevention

The NATS server that's built into afakt isn't affected.

## Detection

`/readyz` shows `"nats":false`, but the server doesn't log it.

In the Docker deployment, Docker marks the container unhealthy, and that health status is what a person can see. Each run of the updater then logs `Server isn't healthy, and there's no newer release to try` in the journal of `afakt-update.service`. If it did try a newer release, the journal has `Server is down`, with `failed, and so did restoring`.

## Handling

### What afakt does

It tries again about every two seconds, 60 times:

- **After a stop of 5 seconds,** the server reconnected by itself.
- **After a stop of 150 seconds,** it had given up. It never used NATS again, although NATS was back.

NATS can also stop answering without closing its connections, such as when its process hangs. The computer under it still accepts new connections. `/readyz` then shows `"nats":false` within seconds, but the server takes minutes to give up. A trial stopped the process of a NATS 2.15.3 server with a signal, with the code of `df136f820`:

- **It ran again after 3 minutes:** the server was ready within 10 seconds, without a restart.
- **It ran again after 12 minutes:** the server had given up, and stayed unready.

The limit between the two comes from the NATS client's default settings, about 10 minutes.

**For webhooks:** the server logs `can't publish the event of a webhook`, with the delivery ID and the error. It doesn't try again. Somebody can [ask GitHub for the delivery again](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks) within three days. This comes from reading the code and the tests with a stand-in for NATS.

**For the content of workloads:** inputs and outputs are in the `AFAKT_CONTENT` bucket. A write counts only once the database says that the content is available, so these failures don't take away anything that the server has confirmed.

- **The bucket is missing or NATS doesn't answer.** An upload answers 503 with `content-store-unavailable`, and a worker's output gets the same code. The server opens the bucket at each request, so it works again as soon as the bucket is back. It only creates the bucket [at its start](content-store-unavailable.md). A deleted bucket takes its content with it, and a later read answers `content-damaged`.
- **The bucket is full.** A write answers 507 with `content-store-full`, and leaves nothing that anybody can refer to. Room comes back by itself through the [sweep](../architecture/08-crosscutting-concepts.md). It purges messages from the stream directly, so it works without room for a delete marker. Content that a workload refers to stays, and a bucket that's full of it stays full. Nobody has built a way to delete it yet.
- **A sweep fails.** The server logs `couldn't clean up workload content, and tries again` once for each change of the error, and `cleaned up workload content again` when a sweep works. It tries again after five minutes.

### What to do

1. In the Docker deployment, run `systemctl stop afakt-update.timer`, so that no update replaces the server while NATS is away.
2. Bring NATS back, and wait about 10 seconds. If `/readyz` shows `"nats":true`, go to step 5. In the Docker deployment, nothing outside the container can reach `/readyz`. Wait about a minute instead, and run `sudo docker compose -f /etc/afakt/server/compose.yaml ps`. If the server is `healthy`, go to step 5.
3. Before you restart the server, read the agent results that you need. A restart breaks off open model answers. With the built-in Temporal, it can also end the launches that run. For that reason, first [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Without a folder for data, the restart loses [all launches of the built-in Temporal and their results](agent-result-lost.md).
4. Restart the server. It can't start until NATS answers. With the built-in Temporal, follow [the steps after a restart](agent-result-lost.md#what-to-do).
5. In the Docker deployment, run `systemctl start afakt-update.timer`. If an update failed because of the outage, delete `/etc/afakt/server/failed-tag` first, or the updater skips that release.

### Not built yet

The plan has an alarm when the server isn't ready. Nobody has decided whether the server should keep trying for as long as NATS is away, or whether the updater should wait for NATS.
