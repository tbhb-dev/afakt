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
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/nats/bus.go
    names: [Connect, Connected]
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [Enable]
  - file: deploy/compose/server/compose.yaml
---

# The server loses its connection to NATS

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Retry | 2 | 2 | 4 | Reproduced | No |

The server can use a separate NATS server as its message bus. That server can stop, restart, or stop answering.

## Effect

`/readyz` answers 503, and the Docker deployment refuses to update a server that isn't healthy. afakt doesn't send messages through NATS yet, and the rest of the server still works. After a long outage, this lasts until a person restarts the server, so severity is 2.

## Cause

An update of the NATS host, or a network problem. Reproduced with a real NATS server. How often it happens is a guess.

## Prevention

The NATS server that's built into afakt isn't affected.

## Detection

`/readyz` shows `"nats":false` and Docker marks the container unhealthy, but the server doesn't log it.

## Handling

### What afakt does

It tries again every two seconds, 60 times:

- **After a stop of 5 seconds,** the server reconnected by itself.
- **After a stop of 150 seconds,** it had given up. It never used NATS again, although NATS was back.

### What to do

Bring NATS back. If the outage lasted more than about two minutes, restart the server.

### Not built yet

The plan has an alarm when the server isn't ready. Nobody has decided whether the server should keep trying for as long as NATS is away.
