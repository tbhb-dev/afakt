---
type: Fault
title: The server is older than its database
description: After going back to an earlier version, the server refuses a database that the newer version has changed.
x-afakt-id: 01mafp26hhf7hbdz9kxpn81we4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:02:38Z"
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
  - file: internal/adapter/outbound/store/records/migrate.go
    names: [Compare, ErrTooNew]
  - file: deploy/compose/server/update.py
---

# The server is older than its database

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

A new version can change the database's tables, and the database remembers the number of the last change. Someone then starts an older version.

## Effect

Going back to the previous version doesn't work, and the server is down if the new version doesn't run either. The data is intact. Severity is 2.

## Cause

The updater for the Docker deployment goes back to the previous version when a new one isn't healthy. Someone can also start an older build by hand. After a [failed update of the tables](migration-interrupted.md), the previous version still works, because the database is unchanged. Reproduced on SQLite and PostgreSQL by raising the recorded number. Nobody has run the updater with a real Docker. At `00763aa28`, it did go back with a stand-in. The probability is a guess, because nobody has counted.

## Prevention

The updater doesn't check whether the update changed the database. Someone who runs [`afakt server start --try`](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version) with the new version first gets a copy of the built-in database that the earlier version can still use.

## Detection

The start fails at once with `the database is newer than this afakt: run the newer version of afakt`. The error also has both version numbers.

## Handling

### What afakt does

The server exits. The updater logs that the update failed and that the server is down. It doesn't try the failed version again, and installs the next newer one by itself.

### What to do

With the updater, release a later version that fixes the problem. Without it, start the newer version again, or a later one. After a `--try` with the newer version, `server.db.previous` beside the database is a copy to go back to, without what the server stored after the try. To go back, follow the steps in [Try another version](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version), which stop the server first and move `server.db` and `server.db-journal` away together. Keep the server stopped if any step fails.

### Not built yet

The plan is that the previous version always works with the current tables, so that going back is safe.
