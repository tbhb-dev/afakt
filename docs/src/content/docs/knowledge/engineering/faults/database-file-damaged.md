---
type: Fault
title: Something damages the server's database file
description: The server can't open its built-in database, so it doesn't start.
x-afakt-id: 01mafp2750edhvab9xs3zqt4a5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 2
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: low
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open]
  - file: internal/bootstrap/server/store.go
    names: [openStore]
---

# Something damages the server's database file

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Fail | Low | 3 | 2 | 2 | Reproduced | No |

With `AFAKT_VM_ASSETS` set, the server keeps its built-in database in `run/server.db`. A failing disk or another program can damage that file.

## Effect

The server doesn't start. No afakt command stores anything in this database yet, so the damage doesn't lose any work. Severity is 3.

## Cause

A failing disk, or another program that writes to the file. Reproduced by filling the file with random bytes. Nobody has tried damage that leaves the start of the file intact. It may take longer to show. Occurrence is 2, a guess, because SQLite can recover from a crash or a power loss.

## Prevention

SQLite's own protection against half-finished writes. afakt doesn't copy the file.

## Detection

The start fails at once, names the file and says `file is not a database`.

## Handling

### What afakt does

The server exits with the error, and leaves the file alone.

### What to do

Move the file away and start the server, which makes an empty one.

### Not built yet

Nobody has decided on backups.
