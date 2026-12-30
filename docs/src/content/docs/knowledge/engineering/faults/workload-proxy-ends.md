---
type: Fault
title: A workload proxy ends during a start
description: The workload proxy stops before the main process reports its exit.
x-afakt-id: 01mb3hdv35ev1a5h9r7rveabw1
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T14:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/supervisor/lifetime_internal_test.go#TestKilledProxyEndsSession"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/session.go
    names: [awaitExit]
  - file: internal/modules/workloads/internal/adapters/vmprovider/serve.go
    names: [supervise]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
---

# A workload proxy ends during a start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Stop | 4 | 2 | 8, critical | Reproduced | Stand in |

The supervisor uses one proxy for the workload's guest session. A proxy can stop while the main process still runs.

## Effect

The supervisor loses the guest session. The workload ends, and the worker can lose the main process's exit status and work that the process had yet to save.

## Cause

The proxy process crashes or something kills it. The test kills the proxy while a stand-in guest waits to report its command's exit. The probability is an estimate.

## Prevention

None.

## Detection

The supervisor's log reports `read the container's exit` when it loses the guest session before the exit code arrives.

## Handling

### What afakt does

The supervisor ends the virtual machine when the guest session ends. The worker retains the start's records.

### What to do

Read the supervisor log for the start, then investigate the proxy failure before retrying the workload.

### Not built yet

Recovery of the guest session would require a new connection and proof of its authority.
