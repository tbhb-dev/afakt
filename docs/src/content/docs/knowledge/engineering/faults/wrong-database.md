---
type: Fault
title: The server gets another program's database
description: The server takes the database for its own, and can change it.
x-afakt-id: 01mafp273hexqs2cxkphe1gb8j
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate, Compare, ErrTooNew]
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [checkVersion, migrateDatabase]
  - file: internal/platform/database/migrate.go
    names: [Migrate, Compare, ErrTooNew]
  - file: internal/platform/database/postgres/store.go
    names: [migrateDatabase]
---

# The server gets another program's database

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 3 | 2 | 6, critical | Reproduced | No |

Someone gives the server a wrong PostgreSQL address, or shares one database between programs. The server recognizes its own database only by the table `schema_migrations` and the number in it. Other programs use that name too.

## Effect

What happens depends on what the other program keeps there:

- **Its own `schema_migrations` table, at a lower number than afakt's newest.** The server runs its own next steps there. If a step needs a missing table from an earlier step, it fails. The database [undoes them all](migration-interrupted.md), and the server stops. After number 0 or 19, or if the table is empty, the steps can all work. Step 20 creates `workers` without needing any other table. The server then starts. It has put its own number into the other program's record, and that program may refuse to start.
- **The same table at afakt's newest number.** The server starts, but none of its own tables exist, so it can't use secrets.
- **The same table at a higher number than afakt knows, or with other columns.** The server stops without a change to the database.
- **No such table.** The server adds its tables next to the other program's. If the other program already uses one of the names, the server stops without a change.

Severity is 3 because a person has to repair the other program's record.

## Cause

A wrong address or a shared database can cause this. Nobody has counted how often.

On PostgreSQL 18, the real server reproduced the failures after numbers 3 and 7 at `50bab31a4`, and the other cases at `579dec05`. A separate trial ran step 20 alone. It created `workers` in a schema that held only `schema_migrations` at number 19. Evidence for the other numbers, a name in use, and the error about secrets comes from reading the code.

## Prevention

None. The server's manual page doesn't say that afakt needs a database of its own.

## Detection

If the server stops, its error doesn't mention another program. Examples are `ERROR: relation "projects" does not exist`, `ERROR: relation "secrets" does not exist`, and `the database is newer than this afakt`. If the table has no column `version` with a number, the error says only that the server can't open the database.

If the server starts without its deployment ID, it logs `secrets unavailable: the database didn't give its ID`. If it added all its tables, it doesn't show an error.

## Handling

### What afakt does

It doesn't notice that the database belongs to something else.

### What to do

Don't delete the database. Find out which program uses it, and give afakt an empty one. If the number in `schema_migrations` changed, put back the other program's own value.

### Not built yet

The plan is that the server refuses a database that it can't identify as its own, and leaves it unchanged.
