---
type: Fault
title: The workload proxy can't reach a name server on its own computer
description: On Windows, the sandbox refuses the workload proxy a name server that runs on the same computer, so lookups with such a resolver fail.
x-afakt-id: 01mb6c4n03fph8pxw07wyzr33g
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T15:45:00Z"
x-afakt-fault-step: connect
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/windows/proxysandbox/refusals_windows_test.go#TestSandboxRefusesTheSupervisor"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/windows/proxysandbox/sandbox_windows.go
    names: [capabilities]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The workload proxy can't reach a name server on its own computer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

The workload proxy is to [look names up](../../rfcs/0019-workload-trust-boundary/processes.md#name-lookups) at the computer's name servers. On some computers, the only name server is a resolver on the computer itself, such as one at `127.0.0.1` that a filter or a virtual private network installs.

## Effect

On Windows, lookups from a workload fail with such a resolver, so its programs can't connect to names. A name server on another computer, on a public or a private network, works. Severity is 3.

## Cause

[Windows blocks loopback](https://learn.microsoft.com/en-us/windows/uwp/communication/interprocess-communication) for a program in an AppContainer. In a trial on Windows 11, the sandbox refused a name server at `127.0.0.1` and at `::1` over UDP and TCP, and a TCP connection to the computer's own network address. Only an exemption that needs an administrator lifts that, and afakt doesn't ask for one. The probability is a guess.

## Prevention

None. Give the computer a name server on another computer.

## Detection

None yet, because the proxy doesn't look names up.

## Handling

### What afakt does

It keeps loopback refused, and each lookup stays inside the sandbox.

### What to do

In the computer's network settings, enter a name server that runs elsewhere. Then start the workload again.

### Not built yet

The proxy doesn't look names up yet.
