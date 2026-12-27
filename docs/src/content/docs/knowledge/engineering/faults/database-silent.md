---
type: Fault
title: The database accepts a connection but doesn't answer
description: The server waits for 5 seconds while it starts, and then ends without the reason.
x-afakt-id: 01mafp26k0f558yyzns4r851ds
x-afakt-fault-status: draft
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
---

# The database accepts a connection but doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

The server connects to PostgreSQL before it does anything else that shows. Something can accept the connection and then not answer.

## Effect

For 5 seconds, the server's process runs, but it isn't listening and doesn't show anything. Then it ends. Severity is 2 because a person has to fix the database and start the server again.

## Cause

A frozen database, a proxy without its database, or a port that belongs to another kind of service. Reproduced at `202186ead` with a listener that never answers. The server gave up after 5 seconds. How often it happens is a guess.

## Prevention

None.

## Detection

Nothing for 5 seconds. Then the start fails with `AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: cannot open PostgreSQL database`, the same error as for a [database that's down](service-down-at-start.md).

## Handling

### What afakt does

The server first opens a connection for its lock on the database. It waits 5 seconds for that, and then exits with an error. If that connection works and the address in `AFAKT_POSTGRES_URL` then doesn't answer, such as that of PgBouncer, the server waits for up to a minute. That part comes from reading the code.

### What to do

Check the database, then start the server again.

### Not built yet

Nobody has decided whether the error should say that the database didn't answer.
