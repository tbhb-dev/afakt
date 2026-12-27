---
type: Fault
title: PostgreSQL goes away while the server runs
description: The server loses its lock on the database and stops itself within about 20 seconds. Something has to start it again.
x-afakt-id: 01mag18vgdfqjtdhwmjh4gd49r
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: stop
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestServerLockLost"
    shows: real-service
  - test: "internal/app/ownership/ownership_test.go#TestWatchLockStopsIdleServer"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [restart-during-create.md, server-away-during-request.md]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/lock.go
    names: [Acquire, lockServer, Held]
  - file: internal/app/ownership/ownership.go
    names: [Watch]
  - file: internal/bootstrap/server/secrets.go
    names: [lockCheckInterval]
---

# PostgreSQL goes away while the server runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Stop | 2 | 2 | 4 | Reproduced | Real service, Stand in |

The PostgreSQL server stops, restarts, or doesn't answer while afakt is running.

## Effect

The server stops, and so does the API. The built-in Temporal stops with it and loses its jobs. Once agents run, their [model requests fail](server-away-during-request.md) too. Severity is 2 because the server stays down until something starts it again.

## Cause

An update or a restart of PostgreSQL, or a network problem. Reproduced with PostgreSQL 18 at `579dec05`. A restart of about a second and a longer stop each ended the server. A database that stops answering has the same effect if the server checks its lock in that time. At `202186ead`, 8 seconds were enough with a stand-in for PostgreSQL. How often it happens is a guess.

## Prevention

None.

## Detection

The server logs `server lock lost`. It ends with status 1 and `server-lock-lost: this server no longer holds its database`. Before that, `/readyz` can already answer 200 again, because it uses another connection.

## Handling

### What afakt does

The server ends, and something has to start it again. Its lock on the database lasts as long as one connection. The server checks that connection every 15 seconds, and a check takes 5 seconds at most. If the connection is gone, the server stops on purpose, because another server could have the lock by now. Docker starts it again. On a Mac, nothing does.

Until the server ends, a model request gets status 503 with `database-unavailable` and `Retry-After: 5`, and the agent's program tries again. A test with a locked SQLite database showed that. For PostgreSQL, it comes from reading the code. Once the server has ended, the agent gets [another error](server-away-during-request.md).

There's one exception. If `AFAKT_POSTGRES_URL` leads through a service that shares connections, such as PgBouncer, and `AFAKT_POSTGRES_DIRECT_URL` isn't set, the server has no lock. It then keeps running and connects again. A stand-in showed that at `202186ead`.

### What to do

Bring PostgreSQL back, and then start the server again. In the Docker deployment, Docker does that. A server without a lock connects again by itself.

### Not built yet

The plan has an alarm when the server isn't ready.
