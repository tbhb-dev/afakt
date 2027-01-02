---
type: Fault
title: A killed server leaves its socket file behind
description: The next server replaces the file, or keeps it and doesn't start.
x-afakt-id: 01mafp26xhfqgs2hrd03g5tstx
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:02:38Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/sockets/listen_internal_unix_test.go#TestLeftoverSocket"
    shows: stand-in
  - test: "internal/driver/sockets/listen_internal_unix_test.go#TestSocketKept"
    shows: stand-in
  - test: "internal/adapter/inbound/httpapi/server_test.go#TestServerStatus"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-break: [../../../../../requirements/server/stale-socket.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/server.go
    names: [prepareFolder, serveAll]
  - file: internal/driver/sockets/listen_unix.go
    names: [clearPath, remove]
  - file: internal/platform/httpserver/listen.go
    names: [prepareFolder, listenSocket]
  - file: internal/platform/osdrivers/sockets/leftover.go
    names: [clearPath, unchanged]
  - file: internal/platform/osdrivers/sockets/listen_unix.go
    names: [listen, remove]
  - file: internal/platform/osdrivers/sockets/sockets_windows.go
    names: [listen, remove]
---

# A killed server leaves its socket file behind

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 2 | 2 | 4 | Reproduced | Stand in |

The server can also listen on a Unix socket, which is a file. On a Mac, it does so by default. A normal stop removes the file. A killed server can't.

## Effect

None if the file is in a private folder, as the default one is. In any other folder, the next server doesn't start until someone deletes the file. Severity is 2 because of that second case.

## Cause

`kill -9`, a [crash](server-crash.md), or a power loss, on a server with a socket. A test in the repository reproduces it: it kills a server and starts another one on the same socket. How often it happens is a guess.

## Prevention

None. A killed process can't clean up.

## Detection

The start fails if the server keeps the file. The error on Linux and a Mac has the file's path and `nothing answers on this socket, but afakt deletes only yours, in a folder of yours with mode 0700: check that no server uses it, then delete it`. If the check itself failed, the error has `check if a program answers` and the reason. If a program answers, the error is `server-already-running: a program answers on this socket`. For a normal file or a symbolic link at the path, it's `the file isn't a socket, so afakt keeps it`. Windows shows only the path and the system's own reason. A server that replaces the file doesn't log it.

## Handling

### What afakt does

Before it listens, the server tries to connect to the socket, for at most one second:

- If a program answers, the server exits with `server-already-running` and keeps the file.
- If nothing answers, the server deletes the file and starts. It does that only if the file is still the same socket, and if both the file and its folder belong to the server's user and the folder has mode `0700`. Otherwise it keeps the file and exits.
- If the check ends in a timeout or another error, the server keeps the file and exits.

It never deletes a normal file or a symbolic link.

On Windows, the server doesn't check the file, and exits. `afakt-server-next` does replace a socket there that a killed server left, if its folder has the access list that afakt sets.

### What to do

Don't remove a socket that a program answers on, or a file that isn't a socket. Use the server that answers, or give the new server a socket of its own.

A failed check needs a look first: find out why it failed, and keep the file until you know.

If nothing answers, the next step deletes the file. First confirm that no server or other program uses it. Then delete the stale socket and start again.

### Not built yet

Nothing.
