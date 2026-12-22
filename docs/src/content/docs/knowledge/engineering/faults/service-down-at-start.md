---
type: Fault
title: A service that the server needs is down when it starts
description: The server tries PostgreSQL, NATS and Temporal once each, and exits if one can't be used.
x-afakt-id: 01mafp26mgedxt70p6g6pys75d
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: connect-services
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [Connect]
  - file: internal/adapter/outbound/nats/bus.go
    names: [Connect]
  - file: internal/bootstrap/server/temporal.go
    names: [startTemporal]
  - file: internal/bootstrap/server/run.go
    names: [Run, runServer]
---

# A service that the server needs is down when it starts

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Fail | Medium | 3 | 3 | 2 | Reproduced | No |

The server can use a PostgreSQL database, a NATS message bus and a Temporal service that run elsewhere. When the server starts, one of them can be down or refuse it.

## Effect

The server doesn't start. After a power cut or a host restart, the server is down until all three are up and something starts it again. Severity is 3.

## Cause

A service that's down or still starting, a wrong address, or wrong credentials. Reproduced for all three with a closed port, and for PostgreSQL with a wrong password and a missing database. The occurrence score is a guess, because nobody has counted.

## Prevention

None. Services that aren't named in the settings run inside the server.

## Detection

With a closed port, the command fails within a few seconds and names the service. It doesn't give the reason for PostgreSQL or NATS. Someone can't tell a wrong password from a closed port by reading it.

## Handling

### What afakt does

The server exits with an error and doesn't try again. In the Docker deployment, Docker restarts it until it works.

### What to do

Try the same address and credentials with `psql` or the `nats` command. Fix the service, then start the server.

### Not built yet

Nobody has decided whether the server should wait for its services, or how the error can say why without showing the password.
