---
type: Fault
title: PostgreSQL goes away while the server runs
description: The server loses its database for a while, and uses it again once it's back.
x-afakt-id: 01mag18vgdfqjtdhwmjh4gd49r
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: recover
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 3
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/store.go
---

# PostgreSQL goes away while the server runs

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Recover | Medium | 3 | 3 | 3 | Reproduced | No |

The PostgreSQL server stops, restarts, or doesn't answer while afakt is running.

## Effect

Until the database is back, the server can't store or read anything. Severity is 3 because work that needs it stops, although no afakt command does yet.

## Cause

An update or a restart of PostgreSQL, or a network problem. Reproduced by stopping PostgreSQL 18 for about a second. A longer outage wasn't tried. How often it happens is a guess.

## Prevention

None.

## Detection

`/readyz` answers 503 with `"postgresql":false`. The server doesn't log it, so detection is 3.

## Handling

### What afakt does

The server keeps running and opens a new connection when it next needs one. In the test, `/readyz` was back to 200 within a second.

### What to do

Bring PostgreSQL back, and the server connects to it again by itself. It needs a restart only if [the password changed](database-password-changes.md).

### Not built yet

The plan has an alarm when the server isn't ready.
