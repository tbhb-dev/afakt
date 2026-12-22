---
type: Fault
title: The server is older than its database
description: After going back to an earlier version, the server refuses a database that the newer version has changed.
x-afakt-id: 01mafp26hhf7hbdz9kxpn81we4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Migrate]
  - file: deploy/compose/server/update.py
---

# The server is older than its database

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Fail | Medium | 3 | 3 | 2 | Reproduced | No |

A new version can change the database's tables, and the database remembers the number of the last change. Someone then starts an older version.

## Effect

Going back to the previous version doesn't work, and the server is down if the new version doesn't run either. The data is intact. Severity is 3.

## Cause

The updater for the Docker deployment goes back to the previous version when a new one isn't healthy. Someone can also start an older build by hand. Reproduced on SQLite and PostgreSQL by raising the recorded number. Nobody has run the updater itself. The occurrence score is a guess, because nobody has counted.

## Prevention

None. The updater doesn't check whether the update changed the database.

## Detection

The start fails at once with `no migration found for version 9`. It doesn't say that the database is newer than the server.

## Handling

### What afakt does

The server exits. The updater logs that the update failed.

### What to do

Start the newer version again, or a later one that fixes the problem.

### Not built yet

The plan is that the previous version always works with the current tables, so that going back is safe.
