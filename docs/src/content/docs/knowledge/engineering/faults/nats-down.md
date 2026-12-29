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
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [Enable]
  - file: deploy/compose/server/compose.yaml
  - file: deploy/compose/server/update.py
---

# The server loses its connection to NATS

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Retry | 4 | 2 | 8, critical | Reproduced | No |

The server can use a separate NATS server as its message bus. That server can stop, restart, or stop answering.

## Effect

`/readyz` answers 503. afakt doesn't send messages through NATS yet, and the rest of the server still works. After a long outage, this lasts until something restarts the server. With the built-in Temporal, a restart can end a running agent launch, and without a folder for data it [loses all launches and their results](agent-result-lost.md). Severity is 4, because people lose that work.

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

If NATS stops answering without closing the connection, the server can go on trying for up to about 10 minutes. That comes from the NATS client's default settings, and nobody has tried it.

### What to do

1. In the Docker deployment, run `systemctl stop afakt-update.timer`, so that no update replaces the server while NATS is away.
2. Bring NATS back, and wait about 10 seconds. If `/readyz` shows `"nats":true`, go to step 5. In the Docker deployment, nothing outside the container can reach `/readyz`. Wait about a minute instead, and run `sudo docker compose -f /etc/afakt/server/compose.yaml ps`. If the server is `healthy`, go to step 5.
3. Before you restart the server, read the agent results that you need. A restart breaks off open model answers. With the built-in Temporal, it can also end the launches that run, and the workers have to restart too. Before that, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Without a folder for data, the restart erases the built-in database, and [all launches of the built-in Temporal with their results](agent-result-lost.md).
4. Restart the server. It can't start until NATS answers. With the built-in Temporal, [restart the workers](agent-result-lost.md#what-to-do) too.
5. In the Docker deployment, run `systemctl start afakt-update.timer`. If an update failed because of the outage, delete `/etc/afakt/server/failed-tag` first, or the updater skips that release.

### Not built yet

The plan has an alarm when the server isn't ready. Nobody has decided whether the server should keep trying for as long as NATS is away, or whether the updater should wait for NATS.
