---
type: Fault
title: PostgreSQL goes away while the server runs
description: The server loses its database for a while, and uses it again once it's back.
x-afakt-id: 01mag18vgdfqjtdhwmjh4gd49r
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/store.go
---

# PostgreSQL goes away while the server runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 2 | 2 | 4 | Reproduced | No |

The PostgreSQL server stops, restarts, or doesn't answer while afakt is running.

## Effect

Until the database is back, the server can't store or read anything. Severity is 2 because work that needs it stops, although no afakt command does yet.

## Cause

An update or a restart of PostgreSQL, or a network problem. Reproduced by stopping PostgreSQL 18 for about a second. A longer outage wasn't tried. How often it happens is a guess.

## Prevention

None.

## Detection

`/readyz` answers 503 with `"postgresql":false`. The server doesn't log it.

## Handling

### What afakt does

The server keeps running and opens a new connection when it next needs one. In the test, `/readyz` was back to 200 within a second.

### What to do

Bring PostgreSQL back, and the server connects to it again by itself. It needs a restart only if [the password changed](database-password-changes.md).

### Not built yet

The plan has an alarm when the server isn't ready.
