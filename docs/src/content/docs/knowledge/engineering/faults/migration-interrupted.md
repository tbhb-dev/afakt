---
type: Fault
title: Something interrupts a database update
description: An update of the database's tables stops partway, and the server refuses to start after that.
x-afakt-id: 01mafp26g2eapaf555azdtd3j5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 4
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: high
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestMigrations"
    shows: stand-in
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestMigrations"
    shows: real-service
  - test: "internal/adapter/outbound/store/postgres/store_test.go#TestConcurrentOpen"
    shows: real-service
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate, ErrMigration]
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [migrateDatabase]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [migrateDatabase]
---

# Something interrupts a database update

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Fail | High | 4 | 3 | 2 | Reproduced | Real service, Stand in |

At each start, the server brings its database's tables up to date in numbered steps. It marks a step as unfinished, runs it, then clears the mark. Something can stop it before it clears the mark.

## Effect

The server refuses to start while the mark is there, even after someone fixes the cause. Severity is 4 because a person has to repair the database.

## Cause

Reproduced with the real server:

- The disk filled up while the server was making a new `server.db`.
- A second server started at the same moment on the same new `server.db`. In a loop of 30, this left the database unusable 6 times.
- PostgreSQL refused a step, because a table with that name was already there.

Killing the server during a step should do the same, but nobody has tried it. How often any of these happen is a guess.

## Prevention

If a step fails, the database undoes the whole step. The tables are then as they were. On PostgreSQL, servers that start together take turns. On SQLite, they don't.

## Detection

The start fails at once and says `Dirty database version 5. Fix and force version.`

## Handling

### What afakt does

The server exits. afakt has no command that repairs the database.

### What to do

If nothing in the database matters, stop the servers that use it, move `server.db` or the PostgreSQL database away, and start again with an empty one. Otherwise, compare the tables with the migration files. Then correct the one row in the `schema_migrations` table by hand.

### Not built yet

The plan has an error with a step that someone can follow, and that servers on SQLite take turns too.
