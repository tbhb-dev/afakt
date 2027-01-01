---
type: Fault
title: The server is older than its database
description: After going back to an earlier version, the server refuses a database that the newer version has changed.
x-afakt-id: 01mafp26hhf7hbdz9kxpn81we4
x-afakt-fault-status: approved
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
  - file: internal/platform/database/migrate.go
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

The updater for the Docker deployment goes back to the previous version when a new one isn't healthy. Someone can also start an older build by hand. After a [failed update of the tables](migration-interrupted.md), the previous version still works, because the database is unchanged. Reproduced at `16c05a521` on SQLite and PostgreSQL by raising the recorded number, when the message was a different one. At `579dec05`, the real server also refused a PostgreSQL database with a higher number. Nobody has run the updater with a real Docker. At `00763aa28`, it did go back with a stand-in. The probability is a guess, because nobody has counted.

## Prevention

The updater doesn't check whether the update changed the database.

## Detection

The start fails at once with `the database is newer than this afakt: run the newer version of afakt`. After that, it shows the last table change in the database and the last one that this version knows, both by number. Neither is a version of afakt.

In the Docker deployment, that error is in the server container's log. The journal of `afakt-update.service` has `Server is down`, with `failed, and so did restoring`. Later runs of the updater log `Server isn't healthy, and there's no newer release to try`. Other faults can lead to these messages from the updater too.

## Handling

### What afakt does

The server exits. In the Docker deployment, Docker keeps starting it again, with the same error.

The updater doesn't try the failed version again, and installs the next newer one by itself. If the file `/etc/afakt/server/pin` names the failed version, the updater doesn't install a newer one, and each run fails until someone changes or removes the file.

### What to do

- **With the updater:** release a later version that fixes the problem. If `/etc/afakt/server/pin` names the failed version, put the later version's full Git tag there, or remove the file.
- **Without it:** start the newer version again, or a later one.

If no newer afakt has used this database, check whether it [belongs to another program](wrong-database.md).

### Not built yet

The plan is that the previous version always works with the current tables, so that going back is safe.
