---
type: Fault
title: PostgreSQL goes away while the server runs
description: The server loses its lock on the database and stops itself within about 20 seconds. Something has to start it again.
x-afakt-id: 01mag18vgdfqjtdhwmjh4gd49r
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestServerLockLost"
    shows: real-service
  - test: "internal/app/ownership/ownership_test.go#TestWatchLockStopsIdleServer"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [restart-during-create.md, server-away-during-request.md, agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/lock.go
    names: [Acquire, lockServer, Held]
  - file: internal/app/ownership/ownership.go
    names: [Watch]
  - file: internal/bootstrap/server/run.go
    names: [lockCheckInterval]
---

# PostgreSQL goes away while the server runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Stop | 3 | 2 | 6, critical | Reproduced | Real service, Stand in |

The PostgreSQL server stops, restarts, or doesn't answer while afakt is running.

## Effect

The server stops, and so does the API. The [model requests of running agents](server-away-during-request.md) fail too. A server with the built-in Temporal [loses its agent launches and their results](agent-result-lost.md). Severity is 3 because someone has to repeat those runs. With a separate Temporal service, as in the Docker deployment, the launches stay.

## Cause

An update or a restart of PostgreSQL, or a network problem. Reproduced with PostgreSQL 18 at `579dec05`. A restart of about a second and a longer stop each ended the server. A database that stops answering has the same effect if the server checks its lock in that time. At `202186ead`, 8 seconds were enough with a stand-in for PostgreSQL. How often it happens is a guess.

## Prevention

None.

## Detection

The server logs `server lock lost`. It ends with status 1 and `server-lock-lost: this server no longer holds its database`.

Before that, while PostgreSQL is away, `/readyz` answers 503 with `"postgresql":false`, and the answer to a model request can say `afakt can't read its database`. If PostgreSQL comes back, `/readyz` can answer 200 again before the server ends, because it uses another connection.

## Handling

### What afakt does

The server's lock on the database lasts as long as one connection. The server checks that connection every 15 seconds, and a check takes 5 seconds at most. If the connection is gone, the server stops on purpose, because another server could have the lock by now. Docker starts it again. On a Mac, nothing does.

While the server can't read the database, a model request gets status 503 with `database-unavailable` and `Retry-After: 5`, and the agent's program tries again. A test with a locked SQLite database shows the status and the code. The rest comes from reading the code. Once the server has ended, the agent gets [another error](server-away-during-request.md).

There's one exception. If `AFAKT_POSTGRES_URL` leads through a service that shares connections, such as PgBouncer, and `AFAKT_POSTGRES_DIRECT_URL` isn't set, the server has no lock. It then keeps running and connects again. A stand-in showed that at `202186ead`.

### What to do

1. Bring PostgreSQL back. A server without a lock connects again by itself, so don't restart it.
2. If the server has ended, start it again. In the Docker deployment, Docker does that.
3. If the server uses the built-in Temporal, it no longer has the earlier launches. [Restart the workers and repeat the runs](agent-result-lost.md#what-to-do) that you still want.

### Not built yet

The plan has an alarm when the server isn't ready.
