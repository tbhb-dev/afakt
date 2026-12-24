---
type: Fault
title: The database password changes while the server runs
description: The server keeps the password that it read at the start, and loses the database some time later.
x-afakt-id: 01mafp26s3e2gbq25jmawaycg6
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [Connect]
---

# The database password changes while the server runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | No |

The server reads the password file when it starts and never again. After the password changes, it keeps using the old one.

## Effect

Open connections keep working. When they close, the server can't open new ones. If the connection that holds the server's lock closes too, such as when PostgreSQL restarts, [the server stops](postgresql-down.md). The failure can come long after the password change, which makes the link hard to see. Severity is 2.

## Cause

Changing the password in PostgreSQL and in the file, without a restart. Reproduced with PostgreSQL 18. How often passwords change is a guess.

## Prevention

None. The server's manual page doesn't say that a change needs a restart.

## Detection

`/readyz` answers 503 with `"postgresql":false`. The server doesn't log it. PostgreSQL's own log shows the refused password.

## Handling

### What afakt does

It keeps trying the old password until it loses its lock and stops. The next start reads the new password.

### What to do

Restart the server after each password change.

### Not built yet

Nobody has decided whether the server should read the file again.
