---
type: Fault
title: Someone deletes the server's files while it runs
description: The server goes on without its database file or socket, and says that it's ready.
x-afakt-id: 01mamxr857fb3a3vm23c42pdkc
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [secrets-database-mismatch.md]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/health.go
    names: [Health]
  - file: internal/bootstrap/server/run.go
    names: [serviceChecks]
  - file: internal/adapter/outbound/store/sqlite/lock.go
    names: [LockServer, Held]
---

# Someone deletes the server's files while it runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | No |

On a Mac, the server's database, its lock file, and its sockets are in one folder. People delete that folder to start again with an empty database. If they forget to stop the server first, it keeps running.

## Effect

- **Without the database file,** the server still reads the old records, but can't save anything. A request that creates a secret or an LLM profile fails.
- **Without the lock file,** a second server can start in the same folder, and the first one goes on beside it.
- **Without a socket,** commands and workloads can't reach the server.

Severity is 2, because work stops until someone starts the server again. It doesn't count the deleted records, because the person meant to delete them.

## Cause

Someone deletes the files, or a cleanup tool does. Reproduced at `00763aa28` on Linux with the real server and `AFAKT_STORAGE_ASSETS`. The failed writes come from a small program with the server's database code. Nobody has tried it on a Mac. Probability is 2, a guess.

## Prevention

None. [The manual](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files) says to stop the server first.

## Detection

None from afakt. `/readyz` still answers 200, and `/api/v1/health` still says `ok`. A write fails with `attempt to write a readonly database`, although the permissions are fine.

## Handling

### What afakt does

Nothing. The server goes on until someone stops it.

### What to do

Stop the server and start it again. It makes a new database and new sockets. Stopping it also ends the jobs in the built-in Temporal. The [keychain keeps the values](secrets-database-mismatch.md) of the old secrets.

If two servers run in the same folder, stop both, and then start one.

### Not built yet

Nobody has decided whether the server should watch its files.
