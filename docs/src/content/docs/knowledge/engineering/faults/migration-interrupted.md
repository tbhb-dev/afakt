---
type: Fault
title: Something interrupts a database update
description: An update of the database's tables stops partway, and the server refuses to start after that.
x-afakt-id: 01mafp26g2eapaf555azdtd3j5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:02:38Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestMigrations"
    shows: stand-in
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrations"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestConcurrentOpen"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate, ErrMigration]
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [migrateDatabase]
  - file: internal/adapter/outbound/store/postgres/migrate.go
    names: [migrate, apply]
---

# Something interrupts a database update

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Real service, Stand in |

At each start, the server brings its database's tables up to date in numbered steps. If a step fails, the database keeps a mark that says so. On SQLite, the mark also stays if something stops the server during a step.

## Effect

The server refuses to start while the mark is there, even after someone fixes the cause. Severity is 3 because a person has to repair the database.

## Cause

Reproduced with the real store or server:

- The disk filled up while the server was making a new `server.db`.
- PostgreSQL refused a step, because a table with that name was already there.
- Something ended the server during its first start on SQLite. At `00763aa28`, 42 of 120 databases no longer opened after a `kill -9` within the first 210 ms. A hangup signal, which a closed terminal sends, broke 13 of 60. Ctrl-C and `SIGTERM` did no harm in 60 tries each, because the server finishes the steps first.

An update of an existing database takes the same steps, but nobody has stopped one. How often any of these happen is a guess.

## Prevention

If a step fails, the database undoes the whole step. The tables are then as they were. On PostgreSQL, a server that stops partway doesn't leave anything behind. On SQLite, the mark stays.

Only one server at a time can open a database. A second one exits with `server-already-running: another afakt server uses this database`. Behind PgBouncer or a similar service, and without `AFAKT_POSTGRES_DIRECT_URL`, nothing keeps it off. The servers then take turns.

Both stores have tests for a failed migration and for the server's lock.

## Detection

The start fails at once. On SQLite, the error says `Dirty database version` followed by the version number and `Fix and force version.` afakt has no command for that. On PostgreSQL, the error also says how to correct the mark.

## Handling

### What afakt does

The server exits. afakt has no command that repairs the database.

### What to do

If this was the server's first start, there's nothing in the database yet. If that's so, or if nothing in it matters, stop the servers that use it, move `server.db` or the PostgreSQL database away, and start again with an empty one. If the version that failed ran with `--try` before, `server.db.previous` beside the database is a copy from before the update. It lacks what the server stored after the try. Go back to it as in [Try another version](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version), but with a version that doesn't fail. Otherwise, fix the cause, and compare the tables with the migration files. Then correct the one row in the `schema_migrations` table by hand. On PostgreSQL, the error says what to set.

### Not built yet

The plan is that the error on SQLite has a step that someone can follow.
