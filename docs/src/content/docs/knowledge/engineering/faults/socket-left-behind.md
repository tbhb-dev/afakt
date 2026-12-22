---
type: Fault
title: A killed server leaves its socket file behind
description: The next server can't listen on the socket until someone deletes the file.
x-afakt-id: 01mafp26xhfqgs2hrd03g5tstx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/bootstrap/server/listeners.go
    names: [serveAll]
  - file: internal/bootstrap/server/run.go
    names: [serve]
---

# A killed server leaves its socket file behind

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Fail | Medium | 3 | 3 | 2 | Reproduced | No |

The server can also listen on a Unix socket, which is a file. A normal stop removes the file. A killed server can't.

## Effect

The next server doesn't start until someone deletes the file. Severity is 3.

## Cause

`kill -9`, a [crash](server-crash.md) or a power loss, on a server with `socket` in its settings. Reproduced with `kill -9`. How often it happens is a guess. The socket is off by default.

## Prevention

None. The server doesn't check whether anything still uses the file.

## Detection

The start fails after a few seconds. The error has the file's path and says `address already in use`, which suggests that another server is running.

## Handling

### What afakt does

The server exits.

### What to do

Check that no other server is running. Then delete the file and start again.

### Not built yet

Nobody has decided whether the server should remove a socket file that nothing uses, or how it would check that.
