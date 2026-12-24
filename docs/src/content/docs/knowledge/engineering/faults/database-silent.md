---
type: Fault
title: The database accepts a connection but doesn't answer
description: The server waits without a limit while it starts, and shows neither progress nor an error.
x-afakt-id: 01mafp26k0f558yyzns4r851ds
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:58:53Z"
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

For a minute, the server's process runs, but it isn't listening and doesn't show anything. Then it ends. Severity is 2 because a person has to fix the database and start the server again.

## Cause

A frozen database, a proxy without its database, or a port that belongs to another kind of service. Reproduced with a listener that never answers. The server gave up after 60 seconds. How often it happens is a guess.

## Prevention

None. With `?connect_timeout=5` in the PostgreSQL address, an earlier version of the server gave up after 5 seconds. The server's manual page doesn't mention it.

## Detection

Nothing for a minute. Then the start fails with `cannot open PostgreSQL database`, the same error as for a [database that's down](service-down-at-start.md).

## Handling

### What afakt does

The server waits for a minute, and then exits with an error.

### What to do

Check the database, then start the server again. You don't have to wait for the minute, because Ctrl-C stops it.

### Not built yet

Nobody has decided whether the error should say that the database didn't answer.
