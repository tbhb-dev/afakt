---
type: Fault
title: A killed server leaves its socket file behind
description: The next server can't listen on the socket until someone deletes the file.
x-afakt-id: 01mafp26xhfqgs2hrd03g5tstx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/server/listeners.go
    names: [serveAll]
  - file: internal/bootstrap/server/run.go
    names: [serve]
---

# A killed server leaves its socket file behind

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

The server can also listen on a Unix socket, which is a file. A normal stop removes the file. A killed server can't.

## Effect

The next server doesn't start until someone deletes the file. Severity is 2.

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
