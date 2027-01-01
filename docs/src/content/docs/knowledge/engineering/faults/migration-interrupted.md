---
type: Fault
title: Something interrupts a database update
description: A step of an update of the database's tables fails, or something ends the update partway. The new server keeps the steps that finished and applies the remaining steps at the next start.
x-afakt-id: 01mafp26g2eapaf555azdtd3j5
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:24:00Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestMigrations"
    shows: stand-in
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestMigrationEndsTransaction"
    shows: stand-in
  - test: "test/e2e/afakt-next/killed_test.go#TestKilledFirstStart"
    shows: real-service
  - test: "internal/platform/database/sqlite/store_test.go#TestMigrations"
    shows: stand-in
  - test: "internal/platform/database/postgres/store_test.go#TestMigrations"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrations"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrationLockTimeout"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate, apply, ErrMigration]
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [Open, migrateDatabase]
  - file: internal/platform/database/migrate.go
    names: [Migrate, apply, ErrMigration]
  - file: internal/platform/database/sqlite/store.go
    names: [Open]
  - file: internal/platform/database/postgres/store.go
    names: [Open, migrateDatabase]
---

# Something interrupts a database update

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service, Stand in |

At each start, the server brings its database's tables up to date in a series of steps. In `afakt-server-next`, each step commits in its own transaction with the record that it ran. If a step fails or the server stops during it, the database undoes that step and keeps the steps that already committed. In `afakt-server`, the steps of one start share a transaction and a failure undoes them all.

## Effect

The server doesn't start until the cause is gone. On the new server, the database can already contain some of the new tables or changes to existing tables. Severity is 2 because the server's work stops until a person acts, but nobody loses data.

## Cause

- **The database refuses a step.** For example, another program holds a lock on a table for longer than the role's `lock_timeout`, or a table or an index with that name is already there. The real server reproduced the lock with PostgreSQL 18 at `50bab31a4`. The tests reproduce the name with SQLite and PostgreSQL. If the role has no `lock_timeout`, the server itself gives up a minute after it starts to open the database. That part comes from reading the code.
- **The server's end.** The test ends the real server with `SIGKILL` at 12 or more moments of its first start on SQLite, and each next start works.
- **A failed write, as on a full disk.** Tried only on SQLite with a limit on the size of `server.db`, and not with a full disk. The start failed, and the next one worked without the limit.

How often any of them happens is a guess.

## Prevention

The database rolls back a failed step's changes.

Only one server at a time can open a database. On PostgreSQL, a second one exits with `server-already-running: another afakt server uses this database`. With the built-in database, the error has the path of the folder instead. Behind PgBouncer or a similar service, and without `AFAKT_POSTGRES_DIRECT_URL`, nothing keeps it off. In that case, servers take turns when they update the tables, as they do on SQLite.

Both stores have tests for a failed migration, concurrent first starts, and the server's lock.

## Detection

The start fails. The error says `migrate database`, then the name of the step's file and the database's own reason, such as `0012_allow_profile_load_audit.up.sql: ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)`. A failure before the first step or after the last one gives an error without a filename, for example when the role may not create tables.

If another program holds a lock and the role has no `lock_timeout`, the start fails after a minute, and the error doesn't mention the lock. From reading the code, it ends like `0012_allow_profile_load_audit.up.sql: timeout: context deadline exceeded`.

Each later start fails too until the cause is gone.

## Handling

### What afakt does

The server exits. The next start of the new server applies the steps it hasn't recorded, beginning with the interrupted step. The earlier server tries the whole update again. In the Docker deployment, Docker restarts the server.

### What to do

Remove the cause that the error names, such as a full disk or a program that holds a lock, and start the server again. If the error ends in `context deadline exceeded`, look in PostgreSQL's `pg_locks` and `pg_stat_activity` for a program that holds a lock on one of afakt's tables. You don't have to repair the database. If the error says that a table already exists or is missing, check whether the database [belongs to another program](wrong-database.md).

### Not built yet

Nobody has decided whether the server should set its own `lock_timeout`, so that the error always mentions the lock.
