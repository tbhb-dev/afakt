---
type: Fault
title: Something interrupts a database update
description: A step of an update of the database's tables fails, and the server refuses to start after that. If something ends an update partway, the next start repeats it.
x-afakt-id: 01mafp26g2eapaf555azdtd3j5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:24:00Z"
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
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestMigrationEndsTransaction"
    shows: stand-in
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestConcurrentOpen"
    shows: real-service
  - test: "test/e2e/afakt/killed_test.go#TestKilledFirstStart"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrations"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestConcurrentOpen"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate, apply, Dirty, ErrMigration]
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [migrateDatabase]
---

# Something interrupts a database update

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Real service, Stand in |

At each start, the server brings its database's tables up to date in numbered steps. The steps share one transaction. If something ends the server partway, the database undoes them, and the next start works. If a step itself fails, the database keeps a mark that says so.

## Effect

The server refuses to start while the mark is there, even after someone fixes the cause. Severity is 3 because a person has to repair the database.

## Cause

The database refuses a step, for example because a table or an index with that name is already there. That's reproduced with SQLite and PostgreSQL. How often it happens is a guess.

On SQLite, these don't leave a mark:

- **The server's end.** The test ends the real server with `SIGKILL` at 12 moments of its first start, and each next start works.
- **A failed write, as on a full disk.** Tried only with a limit on the size of `server.db`, and not with a full disk. The start failed, and the next one worked without the limit.

## Prevention

If a step fails, the database undoes that step. The steps before it stay.

Only one server at a time can open a database. On PostgreSQL, a second one exits with `server-already-running: another afakt server uses this database`. With the built-in database, the error has the path of the folder instead. Behind PgBouncer or a similar service, and without `AFAKT_POSTGRES_DIRECT_URL`, nothing keeps it off. In that case, servers take turns when they update the tables, as they do on SQLite.

Both stores have tests for a failed migration, concurrent first starts, and the server's lock. A SQLite test confirms that the update to the list of secret types keeps a profile and the secret it refers to. SQLite still prevents deletion of that secret while the profile uses it.

## Detection

The start fails at once. The error has `migrate database`, the name of the step's file, and the database's own reason, such as `SQL logic error` with the name of a table that already exists. Each later start says `Dirty database version` with the version number, and how to correct the mark.

## Handling

### What afakt does

The server exits. afakt has no command that repairs the database.

### What to do

If nothing in the database matters, stop the servers that use it, move `server.db` together with `server.db-journal` (or the PostgreSQL database) away, and start again with an empty one. After a `--try` with the version that failed, `server.db.previous` beside the database is a copy from before the update, without what the server stored after the try. To go back to it, follow the steps in [Try another version](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version), which stop the server first and move `server.db` and `server.db-journal` away together. Keep the server stopped if any step fails. After they all succeed, start a version that doesn't fail. Otherwise, fix the cause, and compare the tables with the migration files. Then correct the one row in the `schema_migrations` table by hand, as the error says.

### Not built yet

Nothing.
