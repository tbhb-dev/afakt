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
  - test: "internal/adapter/inbound/supervisorlink/result_internal_test.go#TestOutcomeRoute"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [restart-during-create.md]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/lock.go
    names: [Acquire, lockServer, Held]
  - file: internal/app/ownership/ownership.go
    names: [Watch]
  - file: internal/bootstrap/server/server.go
    names: [lockCheckInterval]
  - file: internal/adapter/outbound/store/records/ends.go
    names: [RecordOutcome, ConfirmEnd, claimant]
  - file: internal/adapter/outbound/store/records/stops.go
    names: [StopStart]
  - file: internal/adapter/inbound/supervisorlink/result.go
    names: [outcome, end, refuseClaim]
  - file: internal/platform/database/postgres/lock.go
    names: [Acquire, lockServer, Held]
  - file: internal/platform/database/postgres/store.go
    names: [Open, Await, Connect]
  - file: internal/platform/database/database.go
    names: [Connected]
  - file: cmd/afakt-server-next/run.go
    names: [serve, start]
---

# PostgreSQL goes away while the server runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Stop | 2 | 2 | 4 | Reproduced | Real service, Stand in |

The PostgreSQL server stops, restarts, or doesn't answer while afakt is running.

## Effect

The server stops, and so does the API. Severity is 2, because the server stays down until something starts it again.

A server with a [key file](../architecture/secrets/stores.md#linux-server) can have running agents, and they lose it [as after a crash](server-crash.md#effect). A server without one can't create secrets with PostgreSQL. None of its LLM profiles is ready then, and it refuses each agent launch.

The key file also moves the sign-ins into PostgreSQL. The server starts a renewal only while PostgreSQL answers. A loss after that, while `agy` or `codex` renews a sign-in, can cost the replacement, and [a person may have to sign in again](sign-in-not-renewed.md).

## Cause

An update or a restart of PostgreSQL, or a network problem. Reproduced with PostgreSQL 18 at `579dec05`. A restart of about a second and a longer stop each ended the server. A database that stops answering has the same effect if the server checks its lock in that time. At `202186ead`, 8 seconds were enough with a stand-in for PostgreSQL. How often it happens is a guess.

## Prevention

None.

## Detection

The server logs `server lock lost`. It ends with status 1 and `server-lock-lost: this server no longer holds its database`.

Before that, while PostgreSQL is away, `/readyz` answers 503 with `"postgresql":false`. If PostgreSQL comes back, `/readyz` can answer 200 again before the server ends, because it uses another connection.

## Handling

### What afakt does

The server's lock on the database lasts as long as one connection. The server checks that connection every 15 seconds, and a check takes 5 seconds at most. If the connection is gone, the server stops on purpose, because another server could have the lock by now. Docker starts it again. On a Mac, nothing does.

If the server can't save a worker report, it logs the database error with the report's trace ID, once for each worker until the reason changes or a report works. It answers 503 with `database-unavailable` if the connection is still open. From reading the code, a save can still finish after the server loses its lock because the check runs separately. A named worker logs `worker report failed` with `couldn't save the report`, or with `No afakt server answers on this computer` once the server has ended. It goes on running and tries again every ten seconds. Nobody has to restart it.

Messages about how an instance ended get the same 503, and the worker repeats them until the server answers. A request to stop the instance fails with `internal-error` or `timeout`, and the person tries it again. A repeated message or request doesn't change the record.

On `main`, those messages go to `/v1/starts/{id}/outcome` and `/v1/starts/{id}/end`, and the request goes to `POST /api/v1/workloads/{id}/starts/{start}/stop`. A start in these paths is an instance.

There's one exception to the stop. If `AFAKT_POSTGRES_URL` leads through a service that shares connections, such as PgBouncer, and `AFAKT_POSTGRES_DIRECT_URL` isn't set, the server has no lock. A stand-in showed at `202186ead` that the server keeps running and connects again. Without the lock it still refuses worker reports with `workers-unavailable`. From reading the code and from tests of the routes, `afakt worker list` and the commands that change a worker (`label`, `cordon`, `uncordon`, and `remove`) then fail with `workers-unavailable` too, and the server neither reads nor changes its workers.

### What to do

1. Bring PostgreSQL back. A server without a lock connects again by itself, so don't restart it.
2. If the server has ended, start it again. In the Docker deployment, Docker does that.

### Not built yet

The plan has an alarm when the server isn't ready.
