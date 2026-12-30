---
type: Fault
title: The workload proxy ends by itself
description: The process that reads a workload's guest crashes or reaches its memory limit while the workload runs.
x-afakt-id: 01mb3hdv35ev1a5h9r7rveabw1
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T13:00:45Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The workload proxy ends by itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

The [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) has the guest's one connection and each connection to a site.

## Effect

Every connection of the workload ends at once, and so does the workload. Severity is 4, because people lose work that isn't on the workspace disk yet.

## Cause

A bug in the code that reads hostile data, or too much of that data for the memory limit.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The first version destroys the virtual machine and reports the instance as `Lost`. After that, a step in the plan gives the workload [30 seconds for a new connection](../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection), with a new proxy.
