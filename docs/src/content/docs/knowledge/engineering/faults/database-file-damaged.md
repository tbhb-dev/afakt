---
type: Fault
title: Something damages the server's database file
description: The server can't open its built-in database, so it doesn't start.
x-afakt-id: 01mafp2750edhvab9xs3zqt4a5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:14:33Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [secrets-database-mismatch.md]
x-afakt-code:
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open, address]
  - file: internal/platform/database/sqlite/store.go
    names: [Open, address]
---

# Something damages the server's database file

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 1 | 3 | Reproduced | No |

The server keeps its built-in database in `server.db` on every system. By default, the file is in `~/Library/Application Support/dev.afakt/run` on a Mac, `~/.local/state/afakt` on Linux and `%LOCALAPPDATA%\afakt\server` on Windows. [The server's manual page](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files) says which settings move it. A failing disk or another program can damage that file.

## Effect

The server doesn't start. The database contains the records of secrets and the LLM profiles, but no work yet. Severity is 3, because a person has to create both again.

## Cause

A failing disk, or another program that writes to the file. Reproduced by filling the file with random bytes. Damage to everything after the first 8 KiB stopped the start too. Nobody has tried less damage. It may take longer to show. Probability is 1, a guess, because SQLite can recover from a crash or a power loss.

## Prevention

SQLite's own protection against half-finished writes. The server also waits at each commit until the disk has it, so that a power loss doesn't undo what's saved. afakt never copies the file.

## Detection

The start fails at once and names the file. The error says `file is not a database`, or `database disk image is malformed` if the beginning of the file is intact.

## Handling

### What afakt does

The server exits with the error, and leaves the file alone.

### What to do

Stop the server, and move `server.db` and `server.db-journal` away together. Then start the server. If there's no database, it makes an empty one, which [doesn't know your secrets](secrets-database-mismatch.md).

### Not built yet

The plan is that the server goes into [safe mode](../architecture/fdir/responses.md#safe-mode) if it notices the damage while it runs. Nobody has decided on backups.
