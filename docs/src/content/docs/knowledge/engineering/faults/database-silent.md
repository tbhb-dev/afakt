---
type: Fault
title: The database accepts a connection but doesn't answer
description: The server waits without a limit while it starts, and shows neither progress nor an error.
x-afakt-id: 01mafp26k0f558yyzns4r851ds
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: server
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: service-down
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/postgres/store.go
    names: [Connect, Open]
  - file: internal/adapter/outbound/store/records/store.go
    names: [Open]
---

# The database accepts a connection but doesn't answer

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Server | Ignore | Medium | 3 | 3 | 5 | Reproduced | No |

The server connects to PostgreSQL before it does anything else that shows. Something can accept the connection and then say nothing.

## Effect

The server isn't listening, but its process is running. Whoever started it sees nothing. Severity is 3.

## Cause

A frozen database, a proxy without its database, or a port that belongs to another kind of service. Reproduced with a listener that never answers. The server was still waiting after 45 seconds, when the test ended. How often it happens is a guess.

## Prevention

None by default. With `?connect_timeout=5` in the PostgreSQL address, the server gave up after 5 seconds in the test. The server's manual page doesn't mention it.

## Detection

None from afakt, so detection is 5. In the Docker deployment, the container turns unhealthy.

## Handling

### What afakt does

It waits forever.

### What to do

Stop the server with Ctrl-C. Check the database, then start again.

### Not built yet

Nobody has decided how long the server should wait before it gives up and says so.
