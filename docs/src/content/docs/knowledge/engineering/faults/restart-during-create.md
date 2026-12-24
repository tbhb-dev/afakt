---
type: Fault
title: The server restarts during a create
description: The server's built-in Temporal forgets the job, and nobody finishes the workload's record.
x-afakt-id: 01mafn0a02fd8bzafny9t8k8bw
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T02:08:58Z"
  x-afakt-contributors:
    - role: assisted
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-23T21:02:40Z"
x-afakt-fault-step: restart
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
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

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 3 | 2 | 6, critical | Reproduced | No |

The server's built-in Temporal keeps its jobs in memory, but the database is a file. If the server restarts during a create or its cleanup, it forgets the job, and the record stays.

## Effect

The record says `provisioning` or `terminating` forever. If a virtual machine had started, it may keep running with nothing in charge of it. Severity is 3, because a person has to repair both.

## Cause

Any restart, update or [crash](server-crash.md) of the server during a create. Reproduced with a stand-in guest and the real built-in Temporal. A create has 6 hours at most, and how often a restart hits one is a guess. No afakt command creates a worker's workload yet. Only a program that talks to Temporal directly can.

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
