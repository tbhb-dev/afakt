---
type: Fault
title: The server restarts during a create
description: Without a folder, the server's built-in Temporal forgets the job, and nobody finishes the workload's record.
x-afakt-id: 01mafn0a02fd8bzafny9t8k8bw
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:56:03Z"
x-afakt-fault-step: restart
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/temporalserver/running.go
    names: [Open]
  - file: internal/adapter/outbound/temporalserver/history.go
    names: [history]
  - file: internal/adapter/outbound/store/sqlite/store.go
    names: [Open]
---

# The server restarts during a create

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 3 | 1 | 3 | Read in code | No |

A server with PostgreSQL can run without a folder for data. Its built-in Temporal then keeps its jobs in memory. If such a server restarts while a job creates or cleans up a workload, it forgets the job. The workload's record stays in the database. This can't happen yet. [The design has such jobs](../architecture/workloads/lifecycle.md#path-of-a-command), but so far, afakt has only the database table for the records.

Agent launches are jobs in Temporal already, but have no such record. A restart of the server during one [can cost the result](agent-result-lost.md#prevention). Without a folder for data, Temporal also forgets the launch.

## Effect

The record says `provisioning` or `terminating` forever. If a virtual machine had started, it may keep running with nothing in charge of it. Severity is 3, because a person has to repair both.

## Cause

Any restart, update or [crash](server-crash.md) of a server with PostgreSQL and the built-in Temporal, but without a folder for data, during a create. A lost connection to PostgreSQL counts too, because [it stops the server](postgresql-down.md). This comes from reading the code. Probability is 1, a guess, because these settings are unusual together, and a restart also has to hit a create.

## Prevention

A separate Temporal service keeps the job. The built-in one does too if the server has [a folder for data](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files), as it does by default. In a test, a workflow that waits goes on after the server stops, or gets a `SIGKILL`, and starts again.

## Detection

None. Someone notices only that the record still says `provisioning` or `terminating`, or that an `afakt-workload` process runs on.

## Handling

### What afakt does

Nothing.

### What to do

Nothing yet, because afakt doesn't write such records. If an `afakt-workload` process runs on after a restart, leave it alone. It can belong to a local workload or an agent launch, and ending it ends the work in there. After a restart during an agent launch, follow [the steps for its launches and workers](agent-result-lost.md#what-to-do).

### Not built yet

The plan is that a crash of the server doesn't lose a create. When it starts, and every minute, the server [looks for workloads whose Workload workflow is missing](../architecture/workloads/workflows/workload/faults.md#recovery) and starts one for each, so that their pending instances and deletions go on.
