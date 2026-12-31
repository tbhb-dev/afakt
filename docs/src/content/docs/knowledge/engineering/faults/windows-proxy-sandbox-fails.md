---
type: Fault
title: Windows can't start the workload proxy in its sandbox
description: Windows refuses the AppContainer profile or the start of the workload proxy in it, so the workload doesn't start.
x-afakt-id: 01mb5tg6g7eefax832nkk0m8fb
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T10:35:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/windows/proxysandbox/sandbox_windows_test.go#TestSandboxSaysWhyItFails"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/windows/proxysandbox/sandbox_windows.go
    names: [New, Start, Delete]
  - file: internal/modules/workloads/internal/osdrivers/proxyproc/process_windows.go
    names: [Start]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# Windows can't start the workload proxy in its sandbox

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

On Windows, the supervisor starts the workload proxy in [an AppContainer of its own](../architecture/workloads/windows-vmm.md#proxy) for each instance.

## Effect

The workload doesn't start. Nobody loses work, because no virtual machine has booted. Severity is 2.

## Cause

Windows refuses to make the AppContainer profile, or to start the program in it, such as under a policy of the computer. Or the proxy's program is missing.

The probability is a guess.

## Prevention

None.

## Detection

The start fails. The error has `set up the workload proxy's sandbox` if Windows refused the profile, and `start the workload proxy in its sandbox` if it refused the start. The reason from Windows follows.

## Handling

### What afakt does

The supervisor doesn't boot the virtual machine, and the start fails. No setting starts the proxy without its sandbox. It deletes the profile after the proxy's end. If that fails, the supervisor's log has `delete the workload proxy's sandbox`, and the workload's end goes on.

### What to do

Read the supervisor's log. Remove the policy that refuses AppContainers, or install afakt again if the program is missing.

### Not built yet

A profile that a crash of the supervisor left behind stays on the computer.
