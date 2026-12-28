---
type: Fault
title: Someone deletes the server's files while it runs
description: The server goes on without its database file, lock file, or socket. It isn't ready until its own files are back, and its log says what to do.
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
x-afakt-tests:
  - test: "test/e2e/afakt/files_test.go#TestServerMissesFiles"
    shows: real-service
  - test: "internal/adapter/outbound/serverfiles/serverfiles_test.go#TestOwnFilesFollowPath"
    shows: stand-in
  - test: "internal/adapter/outbound/serverfiles/serverfiles_test.go#TestWatchLogsLostFile"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [secrets-database-mismatch.md]
x-afakt-code:
  - file: internal/adapter/outbound/serverfiles/serverfiles.go
    names: [look, Present, Watch]
  - file: internal/bootstrap/server/store.go
    names: [databaseFiles]
  - file: internal/bootstrap/server/run.go
    names: [addFileChecks]
  - file: internal/bootstrap/server/listeners.go
    names: [listen, serveAll]
  - file: internal/adapter/outbound/store/sqlite/lock.go
    names: [Acquire, lockServer]
---

# Someone deletes the server's files while it runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | Real service, Stand in |

On a Mac, the server's database, its lock file, and its sockets are in one folder. People delete that folder to start again with an empty database. If they forget to stop the server first, it keeps running.

## Effect

- **Without the database file,** the server still reads the old records, but can't save anything. A request that creates a secret or an LLM profile fails.
- **Without the lock file,** a second server can start in the same folder, and the first one goes on beside it. Only the first one reports the lost file.
- **Without a socket,** commands and workloads can't reach the server.

Severity is 2, because work stops until someone starts the server again. It doesn't count the deleted records, because the person meant to delete them.

## Cause

Someone deletes the files, or a cleanup tool does. Reproduced at `00763aa28` on Linux with the real server and `AFAKT_STORAGE_ASSETS`. The failed writes come from a small program with the server's database code. Nobody has tried it on a Mac. Probability is 2, a guess.

## Prevention

None. [The manual](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files) says to stop the server first.

## Detection

- **`/readyz`** answers 503 at the next request, with `"database":false` for the database file or its lock file, `"socket":false` for the API socket, and `"model_socket":false` for [`link.sock`](model-socket-missing.md) when the server listens for local model requests. It answers 200 again once the server's own file is back.
- **The log** has a line within 15 seconds, even if nobody asks `/readyz`. For the database files and `server.sock`, it has `server-folder-deleted`, the file's name, and `someone deleted or replaced this file, so stop the server and start it again`. For `link.sock`, it reports [`model-socket-missing`](model-socket-missing.md) instead. Another line with `ended` follows when the file is back.

If the system can't say which file is there, for example because a parent folder is now a file, the server isn't ready either. The log line is then `server not ready`, with the file's name and the system's reason.

A write to the database fails with `attempt to write a readonly database`, although the permissions are fine.

## Handling

### What afakt does

It only reports the lost file, and goes on until someone stops it. It doesn't end by itself, because a file can be away for only a moment, and every agent stops when the server ends.

### What to do

Move the file back if you moved it. A copy doesn't help, because the server still has the first file open.

If the file no longer exists, restart the server. It makes a new database and new sockets. Stopping it also ends the jobs in the built-in Temporal. The [keychain keeps the values](secrets-database-mismatch.md) of the old secrets.

If two servers run in the same folder, stop both, and then start one.

### Not built yet

After someone deletes the lock file, a second server can still start in the same folder. afakt doesn't prevent that yet.
