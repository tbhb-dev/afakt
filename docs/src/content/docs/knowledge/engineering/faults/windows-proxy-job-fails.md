---
type: Fault
title: Windows can't put the workload proxy in its job
description: Windows refuses to set up the job object of the workload proxy, or to put the proxy in it, so the workload doesn't start.
x-afakt-id: 01mb6c4jmjf1abvv1sngq1yxa9
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T15:45:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/proxyproc/links_windows_test.go#TestLimitHoldsOneProcess"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/proxyproc/process_windows.go
    names: [LimitMemory]
  - file: internal/modules/workloads/internal/adapters/supervisor/proxy.go
    names: [run]
  - file: internal/platform/osdrivers/windows/jobobject/limit_windows.go
    names: [NewLimited]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# Windows can't put the workload proxy in its job

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

On Windows, the supervisor puts the workload proxy in [a job object](../architecture/workloads/windows-vmm.md#proxy). The job allows one process and limits its memory, and the proxy ends with the supervisor. The proxy gets the handover only once it's in the job.

## Effect

The workload doesn't start. Nobody loses work, because no virtual machine has booted. Severity is 2.

## Cause

Windows refuses one of the calls that make the job object, set its limits, and put the proxy in. The proxy can also end before the supervisor puts it in.

Nobody has seen Windows refuse one, so the probability is a guess.

## Prevention

None.

## Detection

The start fails, and the error has `limit the workload proxy`, with the reason from Windows.

## Handling

### What afakt does

The supervisor ends the proxy, which has no credential yet, and doesn't boot the virtual machine. No setting starts the proxy without its job.

### What to do

Read the supervisor's log, and start the workload again. If it fails again, report the reason.

### Not built yet

No test makes Windows refuse the job. The test that the fault names shows that a job that's set up allows one process.
