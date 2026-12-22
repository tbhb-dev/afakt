---
type: Fault
title: The server restarts during a create
description: The server's built-in Temporal forgets the job, and nobody finishes the workload's record.
x-afakt-id: 01mafn0a02fd8bzafny9t8k8bw
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workers
x-afakt-fault-step: restart
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 4
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: high
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/bootstrap/server/temporal.go
    names: [startTemporal]
  - file: internal/bootstrap/server/store.go
    names: [openStore]
  - file: internal/bootstrap/server/workload_darwin.go
    names: [configureWorkloads]
---

# The server restarts during a create

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workers | Ignore | High | 4 | 3 | 5 | Reproduced | No |

The server's built-in Temporal keeps its jobs in memory, but the database is a file. If the server restarts during a create or its cleanup, it forgets the job, and the record stays.

## Effect

The record says `provisioning` or `releasing` forever. If a virtual machine had started, it may keep running with nothing in charge of it. Severity is 4, because a person has to repair both.

## Cause

Any restart, update or [crash](server-crash.md) of the server during a create. Reproduced with a stand-in guest and the real built-in Temporal. A create has 10 minutes at most, and how often a restart hits one is a guess. No afakt command creates a worker's workload yet. Only a program that talks to Temporal directly can.

## Prevention

A separate Temporal service keeps the job. With the built-in one, nothing does.

## Detection

None. At the next start, the server finds a virtual machine that's still running, but doesn't log it.

## Handling

### What afakt does

Nothing.

### What to do

Find the `afakt-workload` process and end it, then correct the record by hand.

### Not built yet

Nobody has decided how the server finds and finishes such a create after a restart.
