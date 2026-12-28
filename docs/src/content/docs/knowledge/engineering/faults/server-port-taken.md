---
type: Fault
title: Another program uses the server's port
description: The server can't listen on its port, so it doesn't start.
x-afakt-id: 01mamxr854f6pbge74hhbx4an6
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "test/e2e/afakt/port_test.go#TestPortTaken"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/server.go
    names: [listen, serveAll]
---

# Another program uses the server's port

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Real service |

The server listens on port 8080 of `127.0.0.1` by default. Other development tools often use that port too.

## Effect

The server doesn't start if the other program listens on the same address, and that program isn't affected. Severity is 2, because a person has to choose another port or stop the other program.

**On a Mac, the server can start anyway.** If the other program listens on all addresses, as `*:8080`, there's no error, and requests to `127.0.0.1:8080` reach afakt instead of that program. Linux refuses. A small Go program showed both, and nobody has tried it with the server itself.

## Cause

Another program, or a second afakt server with a folder and a database of its own. A server that [hangs](server-hangs.md) keeps the port as well. Reproduced at `00763aa28` with a second server and another database folder. Probability is 3, a guess, because 8080 is a common choice.

## Prevention

None.

## Detection

The start fails in less than a second, with `listen on`, the address, and the system's reason. On a Mac or Linux, that's `bind: address already in use`. On Windows, it's `bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.` The error ends with `if the port is taken, choose another with --port`. It doesn't say which program has the port. By then, afakt has already opened its database and started its built-in services. If both programs can start on a Mac, you don't get an error.

If the other program is a server with the same data folder or the same database, the error is `server-already-running: another afakt server uses the folder` with its path, or `server-already-running: another afakt server uses this database`.

## Handling

### What afakt does

The server exits with status 1. It doesn't try another port, and leaves the other program alone.

### What to do

`server-already-running: another afakt server uses the folder` and `server-already-running: another afakt server uses this database` are about the lock on the data folder or on the database, and not about a port, so another port alone doesn't help. Use the server that runs already. Stopping it breaks off open model requests. With the built-in Temporal, it also loses all agent launches and [their results](agent-result-lost.md), so read the ones that you need first. To use the same folder or database for another server, stop the first one before you start it.

For a port that's taken, find the program. Use the port from the error if it isn't 8080. On a Mac or Linux, run `lsof -nP -iTCP:8080 -sTCP:LISTEN`. On Windows, `(Get-NetTCPConnection -LocalPort 8080 -State Listen).OwningProcess` in PowerShell prints its process number.

If it's a server of yours, use that one. If it doesn't answer, see [the server stops answering](server-hangs.md). To run a second one beside it, give it its own `AFAKT_STORAGE_ASSETS`, port, and `server.socket`.

If it's another program, also one that listens on `*:8080` on a Mac, start afakt on another port with `--port` or `AFAKT_SERVER_PORT`. The key `port` in the configuration file works too, but a worker on the same computer reads it as well and then wants the same port. In that case, give one of them its own port with `--port`.

### Not built yet

Nothing.
