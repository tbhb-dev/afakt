---
type: Fault
title: Windows doesn't close the workload proxy's job
description: After the workload proxy has ended, closing its job object fails, and the supervisor doesn't report it.
x-afakt-id: 01mb6c4ke1exwsrrancskydhbm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T15:45:00Z"
x-afakt-fault-step: stop
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/proxyproc/links_windows_test.go#TestLimitMemory"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/proxyproc/process_windows.go
    names: [Close]
  - file: internal/modules/workloads/internal/adapters/supervisor/proxy.go
    names: [run]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# Windows doesn't close the workload proxy's job

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 1 | 2 | 2 | Read in code | Stand in |

On Windows, the supervisor closes the workload proxy's [job object](../architecture/workloads/windows-vmm.md#proxy) after the proxy's end.

## Effect

Windows keeps a job object and its completion port until the supervisor ends. The proxy has already ended, so nothing runs in the job. Severity is 1.

## Cause

Windows refuses to close the handle of the job or of its completion port. Nobody has seen that, so the probability is a guess.

## Prevention

None.

## Detection

None. The supervisor drops the error.

## Handling

### What afakt does

Nothing. It still learns whether the proxy went over its memory limit, and the workload ends as it would otherwise. The supervisor belongs to one workload, and Windows closes its handles when it ends.

### What to do

Nothing.

### Not built yet

The supervisor doesn't write the failure into its log. No test makes Windows refuse the close. The one that the fault names closes a job that works.
