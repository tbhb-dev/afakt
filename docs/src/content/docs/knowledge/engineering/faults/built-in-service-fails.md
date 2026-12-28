---
type: Fault
title: A built-in service stops working
description: Temporal, the message bus or the database fails inside the running server, which still says that it's ready.
x-afakt-id: 01mafp26w2fbvssdcrp4rmvd4d
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:02:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/server/run.go
    names: [runServer]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [RegisterAPI, Health, Enable]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
---

# A built-in service stops working

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | No |

By default, Temporal, the message bus and the database all run inside the server's process. One of them can fail while the process goes on.

## Effect

The server says that it's ready while it can't do its job. That hides the problem. Severity is 2 because work stops until a person finds out.

## Cause

Temporal running out of memory, or the database file being on a full disk. Nobody has seen one fail in a running server, so probability is a guess. A test did stop all three. At `00763aa28`, a real server on a full disk still answered 200 to `/readyz`.

## Prevention

None.

## Detection

None. In the test, `/readyz` still answered 200, and `/api/v1/health` still said `ok`. `/readyz` checks services that run outside the server, and whether [the server's own files](server-folder-deleted.md) are still there. It doesn't check whether the built-in services still work.

## Handling

### What afakt does

Nothing.

### What to do

If work stops, restart the server. That clears the jobs in the built-in Temporal.

### Not built yet

The plan is that `/readyz` covers these services too, and an alarm when the server isn't ready.
