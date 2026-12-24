---
type: Fault
title: The server gets another program's database
description: The server takes the database for its own. It can change it, or say that someone should delete it.
x-afakt-id: 01mafp273hexqs2cxkphe1gb8j
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrations"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [CheckRecorded]
  - file: internal/adapter/outbound/store/records/store.go
    names: [ErrOutdated]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [migrateDatabase]
  - file: internal/adapter/outbound/store/postgres/migrate.go
    names: [migrate, apply]
---

# The server gets another program's database

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 4 | 2 | 8, critical | Reproduced | Real service |

Someone gives the server a wrong PostgreSQL address, or shares one database between programs. The server recognizes its own database by two table names, `events` and `schema_migrations`. Other programs use those names too.

## Effect

What happens depends on what the other program keeps there:

- **A table named `events`.** The server stops, says that the database is an old afakt one, and advises you to delete it.
- **Its own `schema_migrations` table, at a low number.** The server runs its next step there and fails. That changes the other program's record, and that program may then refuse to start.
- **The same table at number 8.** The server starts, but it has none of its own tables.
- **Neither table.** The server adds its tables next to the other program's.

Severity is 4 because following the server's own advice loses data.

## Cause

A mistake in the address, or a shared database. A test with the real server and PostgreSQL 18 reproduced each case, before the server's way of running the steps changed. The new code has the same cases. Nobody deleted anything in the test. The probability is a guess, because nobody has counted.

## Prevention

None. The server's manual page doesn't say that afakt needs a database of its own.

## Detection

In the first two cases, the server stops with an error that blames afakt's own database. It doesn't show an error in the last two.

## Handling

### What afakt does

It doesn't notice that the database belongs to something else.

### What to do

Don't delete the database, even if the error says so. Find out which program uses it, and give afakt an empty one. If the number in `schema_migrations` changed, put back the other program's own value.

### Not built yet

The plan is that the server refuses a database that it can't identify as its own, and leaves it unchanged.
