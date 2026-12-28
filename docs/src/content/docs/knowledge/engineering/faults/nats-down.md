---
type: Fault
title: The server loses its connection to NATS
description: The server connects again by itself, and the Docker updater leaves it alone until then.
x-afakt-id: 01mafp26qkf0jsgxvbetfzv8ce
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:58:53Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/nats/bus_internal_test.go#TestConnectsAgain"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [service-down-at-start.md]
x-afakt-code:
  - file: internal/adapter/outbound/nats/bus.go
    names: [Connect, Connected]
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [Enable]
  - file: internal/cmd/afakt/server/healthcheck/healthcheck.go
    names: [Run]
  - file: deploy/compose/server/compose.yaml
  - file: deploy/compose/server/update.py
---

# The server loses its connection to NATS

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 1 | 2 | 2 | Reproduced | Real service |

The server can use a separate NATS server as its message bus. That server can stop, restart, or stop answering.

## Effect

`/readyz` answers 503. Messages through NATS aren't part of afakt yet, so the rest of the server still works. Once NATS is back, the server connects again by itself. Until then, Docker marks the container of a Docker deployment unhealthy, and the updater doesn't install a release. Severity is 1, because it's only a delay.

An outage can also start while the updater replaces the server. In that case the new version [can't start](service-down-at-start.md). Neither can the old one. The server is then down until NATS is back. A restart for any other reason during the outage has the same effect.

## Cause

An update of the NATS host, or a network problem. Reproduced at `a0b1ad5c4` with the real server, a real NATS server, and the updater, with stand-ins for Docker and Git. Once, NATS stopped for 200 seconds while the server ran. Once, it stopped as the updater started the new version. How often it happens is a guess.

## Prevention

The NATS server that's built into afakt isn't affected.

## Detection

`/readyz` shows `"nats":false`, but the server doesn't log it.

In the Docker deployment, Docker marks the container unhealthy. Each run of the updater logs `Leaving the server as it is, because it can't reach` and the names of the services, such as `nats`, in the journal of `afakt-update.service`. If the outage starts during an update, the journal says that the release isn't recorded `as failed, because of no connection to` the service. It can also say `Server is down`.

## Handling

### What afakt does

For as long as it runs, the server tries to connect again about every two seconds, also after NATS refuses its credentials. `TestConnectsAgain` covers both cases with shorter waits.

`afakt server healthcheck` prints each check of a server that isn't ready. Before the updater replaces a server, it runs that command in the container. When the only failed checks are NATS, PostgreSQL, or Temporal, it leaves the server alone. Without an answer, or with a failed check of the server's own, it goes on as usual and can install a newer release.

If an outage makes the new version fail, the updater starts the old one and doesn't write `failed-tag`. A later run tries the same release again. When neither version starts, the reason comes from the container's log.

Reading the code shows two limits:

- A server that gave up at its start can't answer a health check. Until it runs again, each run of the updater tries the newer release and fails while NATS is away.
- A release with its own NATS defect can look like an outage. If it starts and then fails only that check, the updater tries it again on each run, and each try interrupts the server.

### What to do

1. Bring NATS back, and wait about 10 seconds.
2. Ask the server. In the Docker deployment, run `sudo docker compose -f /etc/afakt/server/compose.yaml exec server /afakt server healthcheck`. A ready server exits with status 0 without output. Any other server prints its checks, with `false` for each one that fails.
3. If `"nats":false` stays, check the server's address of NATS and its credentials. Before you restart the server, read the agent results that you need. A restart breaks off open model answers. With the built-in Temporal, it also loses [the agent launches and their results](agent-result-lost.md). On Linux and Windows, it erases the built-in database if that's in memory.
4. In the Docker deployment, the next run of the updater installs any release that waited.

### Not built yet

The plan has an alarm when the server isn't ready.
