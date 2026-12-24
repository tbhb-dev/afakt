---
type: Fault
title: Something damages the server's database file
description: The server can't open its built-in database, so it doesn't start.
x-afakt-id: 01mafp2750edhvab9xs3zqt4a5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [secrets-database-mismatch.md]
x-afakt-code:
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open]
  - file: internal/bootstrap/server/store.go
    names: [openStore]
---

# Something damages the server's database file

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 1 | 2 | Reproduced | No |

On a Mac, and on any system with `AFAKT_STORAGE_ASSETS` set, the server keeps its built-in database in `run/server.db`. On Linux, `storage.assets` does the same, and with `STATE_DIRECTORY` the file is `server.db` in that folder. A failing disk or another program can damage that file.

## Effect

The server doesn't start. None of the commands in afakt store anything in this database yet, so the damage doesn't lose any work. Severity is 2.

## Cause

A failing disk, or another program that writes to the file. Reproduced by filling the file with random bytes. Damage to everything after the first 8 KiB stopped the start too, with `database disk image is malformed`. Nobody has tried less damage. It may take longer to show. Probability is 1, a guess, because SQLite can recover from a crash or a power loss.

## Prevention

SQLite's own protection against half-finished writes. afakt copies the file only for [`afakt server start --try`](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version).

## Detection

The start fails at once, names the file and says `file is not a database`.

## Handling

### What afakt does

The server exits with the error, and leaves the file alone.

### What to do

Move the file away. If there's a `server.db.previous` beside it, rename that copy to `server.db`. It has the data from before the last `--try`. Then start the server, which makes an empty database if there's none. Once afakt keeps secrets, the empty one [doesn't know them](secrets-database-mismatch.md).

### Not built yet

Nobody has decided on backups.
