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
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "test/e2e/afakt-next/files_test.go#TestServerMissesFiles"
    shows: real-service
  - test: "internal/adapter/outbound/serverfiles/serverfiles_test.go#TestOwnFilesFollowPath"
    shows: stand-in
  - test: "internal/adapter/outbound/serverfiles/serverfiles_test.go#TestWatchLogsLostFile"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [agent-result-lost.md, secrets-database-mismatch.md]
x-afakt-code:
  - file: internal/platform/database/sqlite/watch.go
    names: [WatchFiles, Present]
  - file: cmd/afakt-server-next/connections.go
    names: [connect]
  - file: internal/adapter/outbound/serverfiles/serverfiles.go
    names: [look, Present, Watch, ForDatabase]
  - file: internal/bootstrap/server/server.go
    names: [runLocked]
  - file: internal/adapter/inbound/httpapi/server.go
    names: [Serve, listen, serveAll]
  - file: internal/adapter/outbound/store/sqlite/lock.go
    names: [Acquire, lockServer]
---

# Someone deletes the server's files while it runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real service, Stand in |

On a Mac and Linux, the server's database, its lock file, `link.sock`, and the history of the built-in Temporal are in one folder by default. On a Mac, the API's socket is there too. With `AFAKT_STORAGE_ASSETS`, all but the API's socket are in another one. People delete that folder to start again with an empty database. If they forget to stop the server first, it keeps running.

`afakt-server-next` watches `server.db` and `server.db.lock` in its own data folder. The socket checks below apply to the present server.

## Effect

- **Without the database file,** the server still reads the old records, but can't save anything. A request that creates a secret or an LLM profile fails, and so does a model request that has to load a secret. Model requests whose secret is already in memory go on.
- **Without the lock file,** a second server on another port can start in the same folder, and the first one goes on beside it. On a Mac, that also needs a missing `server.sock`, or another `server.socket` for the second server. Only the first one reports the lost file.
- **Without a socket,** commands and workloads can't reach the server.
- **Without `builtin-temporal.db`,** the next start makes an empty history, which [has none of the agent launches](agent-result-lost.md). Nobody has tried what the running Temporal still does without its file.
- **Without `builtin-temporal.port`,** the built-in Temporal gets a new address at the next start.

Severity is 4, because people lose the work of those launches. If a cleanup tool deleted the database, a person also has to create the secrets and LLM profiles again.

## Cause

Someone deletes the files, or a cleanup tool does. Reproduced at `00763aa28` on Linux with the real server and `AFAKT_STORAGE_ASSETS`. The failed writes come from a small program with the server's database code. Probability is 2, a guess.

## Prevention

None. [The manual](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files) says to stop the server first.

## Detection

- **`/readyz`** on the present server answers 503 at the next request, with `"database":false` for the database file or its lock file, `"socket":false` for the API socket, and `"model_socket":false` for [`link.sock`](model-socket-missing.md) when the server has a path for it and allows Unix sockets. It answers 200 again once the server's own file is back.
- **`/readyz`** on `afakt-server-next` answers 503 with `"database":false` while either SQLite file is missing or a different file is in its place. It answers 200 when the original files are back and the other checks pass. The server reuses each answer for one second. The end-to-end test moves and replaces each file in a running server. On Windows, the test moves the lock file. Windows prevents moves of the open database file.
- **The log** has a line within 15 seconds, even if nobody asks `/readyz`. For the database files and `server.sock`, it has `server-folder-deleted`, the file's name, and `someone deleted or replaced this file, so stop the server and start it again`. For `link.sock`, it reports [`model-socket-missing`](model-socket-missing.md) instead. Another line with `ended` follows when the file is back.
- **A command that needs the server,** such as `afakt llm profile create`, fails without the API socket. It says `No afakt server answers on this computer`, with the code `server-unreachable`, although the server still runs.

The server doesn't look at the two files of the built-in Temporal, so neither `/readyz` nor the log says that they're missing.

If the system can't say which file is there, for example because a parent folder is now a file, the server isn't ready either. The log line is then `server not ready`, with the file's name and the system's reason.

**Without the database file,** a model request that has to load a secret fails with status 503, `audit-unavailable`, and `the audit log can't be written`. This comes from reading the code. Creating a secret fails with `audit-unavailable` and `the audit log failed`. For that request, the server's log has the reason, `attempt to write a readonly database`, although the permissions are fine.

## Handling

### What afakt does

It only reports the lost file, and goes on until someone stops it. It doesn't end by itself, because a file can be away for only a moment, and agents can't reach their models while the server is away.

### What to do

If you came here with `server-unreachable`, look for the server with `pgrep -x afakt-server`. If there's none, [the server has ended](server-crash.md#what-to-do). Otherwise, open `/readyz` at its network address. With `"socket":false`, the socket is missing, so go on here. With `"socket":true`, your command looks for it in another place, so compare [`server.socket`](../../../manual/reference/commands/afakt/afakt.toml.5.md) in its configuration with the server's. Without that key, a Mac uses `Library/Application Support/dev.afakt/run/server.sock` below `HOME`, so compare `HOME` too. Linux has no socket without the key.

Move the file back if you moved it. A copy doesn't help, because the server still has the first file open.

If the file no longer exists, the server has to restart. Stopping it breaks off open model requests and can end running agent launches. You also lose:

- **Without `builtin-temporal.db`:** all agent launches and [their results](agent-result-lost.md), if the server uses the built-in Temporal.
- **Without the database file:** the old records of secrets and LLM profiles. Only the running server can still read them.

If `server.sock` is still in place, first read the results that you need. Without the database file, also save the answers of `GET /api/v1/secrets` and `GET /api/v1/llm-profiles`, which have the names. Without `server.sock`, neither is possible.

With the built-in Temporal, the workers have to restart after the server if someone deleted `builtin-temporal.db` or `builtin-temporal.port`. That ends what they run. Before that, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends.

Then stop the server, or both if two run in the same folder, and start one again. It makes the missing files. With the built-in Temporal, also follow [the steps after a restart](agent-result-lost.md#what-to-do). Its address is new if `builtin-temporal.port` was gone, and its namespace is always `afakt`. A new database is empty, but the [keychain keeps the values](secrets-database-mismatch.md) of the old secrets.

### Not built yet

After someone deletes the lock file, a second server on another port can still start in the same folder. afakt doesn't prevent that yet.
