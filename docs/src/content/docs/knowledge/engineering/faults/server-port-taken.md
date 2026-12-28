---
type: Fault
title: Another program uses the server's port
description: The server can't listen on its port, so it doesn't start.
x-afakt-id: 01mamxr854f6pbge74hhbx4an6
x-afakt-fault-status: draft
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

The server doesn't start. The other program isn't affected. Severity is 2, because a person has to choose another port or stop the other program.

## Cause

Another program, or a second afakt server with a folder and a database of its own. A server that [hangs](server-hangs.md) keeps the port as well. Reproduced at `00763aa28` with a second server and another database folder. Probability is 3, a guess, because 8080 is a common choice.

## Prevention

None.

## Detection

The start fails in less than a second with `bind: address already in use`, after `listen on` and the address. By then, the server has already opened its database and started its built-in services. The error doesn't say which program has the port.

If the other program is a server with the same data folder or the same database, the error is `server-already-running: another afakt server uses the folder` with its path, or `server-already-running: another afakt server uses this database`.

## Handling

### What afakt does

The server exits with status 1. It doesn't try another port, and leaves the other program alone.

### What to do

`server-already-running: another afakt server uses the folder` and `server-already-running: another afakt server uses this database` are about the lock on the data folder or on the database, and not about a port, so another port alone doesn't help. Use the server that runs already, or stop it before you start another one with the same folder or database.

For `address already in use`, find the program with `lsof -nP -iTCP:8080 -sTCP:LISTEN`. If it isn't a server of yours, start afakt on another port with `--port`, or set `port` in the configuration file.

### Not built yet

Nobody has decided whether the error should name `--port`.
