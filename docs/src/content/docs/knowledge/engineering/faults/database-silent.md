---
type: Fault
title: The database accepts a connection but doesn't answer
description: The server waits while it starts, for 5 seconds or up to a minute, and then exits with an error.
x-afakt-id: 01mafp26k0f558yyzns4r851ds
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/lock.go
    names: [Acquire, lockServer]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [Connect, Open]
  - file: internal/adapter/outbound/store/records/store.go
    names: [Open]
  - file: internal/platform/database/postgres/lock.go
    names: [Acquire, lockServer]
  - file: internal/platform/database/postgres/store.go
    names: [Connect, Open]
  - file: internal/platform/database/database.go
    names: [Open]
---

# The database accepts a connection but doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

The server connects to PostgreSQL before it does anything else that shows. Something can accept the connection and then not answer.

## Effect

For 5 seconds or up to a minute, the server's process runs, but it isn't listening and doesn't say that it's waiting. Then it ends. Severity is 2 because the server stays down until a person fixes the database and something starts it again.

## Cause

A frozen database, a proxy without its database, or a port that belongs to another kind of service. Reproduced at `202186ead` with a listener that never answers. The server gave up after 5 seconds. How often it happens is a guess.

## Prevention

None.

## Detection

Nothing at first. Then the start fails. The error depends on what doesn't answer:

- If nothing answers the first connection, it's `AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: cannot open PostgreSQL database` after 5 seconds. A [database that's down](service-down-at-start.md) gives the same error.
- If the sign-in works and the database then doesn't answer, it's `lock server: timeout: context deadline exceeded` after 5 seconds.
- If only the address in `AFAKT_POSTGRES_URL` doesn't answer, it's `cannot open PostgreSQL database` after up to a minute, without the names of the variables.

The last two come from reading the code.

## Handling

### What afakt does

The server first opens a connection and takes its lock on the database. It allows 5 seconds for both. Then it connects to the address in `AFAKT_POSTGRES_URL`, which can lead through PgBouncer. It allows up to a minute for that. If either wait runs out, the server exits with an error and doesn't try again. In the Docker deployment, Docker restarts it until it works.

### What to do

Check the database, and PgBouncer if you use it. Then start the server again.

### Not built yet

Nobody has decided whether the error should say that the database didn't answer.
