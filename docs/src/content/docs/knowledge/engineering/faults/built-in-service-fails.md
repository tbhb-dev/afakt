---
type: Fault
title: A built-in service stops working
description: Temporal, the message bus or the database fails inside the running server, which still says that it's ready.
x-afakt-id: 01mafp26w2fbvssdcrp4rmvd4d
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/bootstrap/server/run.go
    names: [serviceChecks]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [RegisterAPI, Health]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
---

# A built-in service stops working

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Ignore | Medium | 3 | 3 | 5 | Reproduced | No |

By default, Temporal, the message bus and the database all run inside the server's process. One of them can fail while the process goes on.

## Effect

The server says that it's ready while it can't do its job. That hides the problem. Severity is 3 because work stops until a person finds out.

## Cause

Temporal running out of memory, or the database file being on a full disk. Nobody has seen one fail in a running server, so occurrence is a guess. A test did stop all three.

## Prevention

None.

## Detection

None. In the test, `/readyz` still answered 200, and `/api/v1/health` still said `ok`. `/readyz` checks only services that run outside the server.

## Handling

### What afakt does

Nothing.

### What to do

If work stops, restart the server. That clears the jobs in the built-in Temporal.

### Not built yet

The plan is that `/readyz` covers these services too, and an alarm when the server isn't ready.
