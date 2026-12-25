---
type: Fault
title: The database fails during a create
description: A create fails because the worker can't record that the workload started.
x-afakt-id: 01mafn0aefea184sbq9191j179
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:56:03Z"
x-afakt-fault-step: record
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/workflow/activities/create.go
    names: [boot, DestroyWorkload]
  - file: internal/workflow/workload.go
    names: [WorkloadCreate]
---

# The database fails during a create

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 2 | 2 | 4 | Reproduced | No |

After a workload starts, the worker records it as `idle`. The database can refuse that write, or save it and then lose the reply.

## Effect

The create fails though the workload was ready. Severity is 2, and there's no work to lose because nobody has used the workload yet.

## Cause

A database that's down or refuses writes for longer than some seconds, or a connection that breaks during the write. A test with a stand-in guest and database reproduced both. How often it happens is a guess. On PostgreSQL, a lost connection also [stops the server](postgresql-down.md) within about 20 seconds. No afakt program picks up such a job yet.

## Prevention

A retry connects to the running workload and doesn't start another.

## Detection

The create fails with the error of the database or its driver. For a PostgreSQL that's down, that can start with ``failed to connect to `user``. afakt adds nothing to it, so it doesn't say that the workload was ready. This comes from reading the code.

## Handling

### What afakt does

It tries three times, close together. Then it depends on what the database saved:

- **If the write failed,** afakt destroys the virtual machine once the database works again, and records `lost`.
- **If the write worked, but its reply didn't arrive on the last try,** the record says `idle`, so afakt leaves the workload running. The caller hears that the create failed.

### What to do

Create the workload again. If a workload from a failed create is still `idle`, end its `afakt-workload` process by hand.

### Not built yet

The plan is to keep a running guest when the database refuses a write. Nobody has decided what happens after a lost reply.
