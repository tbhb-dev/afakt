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
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/supervisor/lifetime_internal_test.go#TestKilledProxyEndsSession"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/proxyproc/links_windows_test.go#TestLimitMemory"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/proxy.go
    names: [run, why]
  - file: internal/modules/workloads/internal/osdrivers/proxyproc/process_windows.go
    names: [LimitMemory]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The workload proxy ends by itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

The [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) has the guest's one connection and each connection to a site.

## Effect

Every connection of the workload ends at once, and so does the workload. Severity is 4, because people lose work that isn't on the workspace disk yet.

## Cause

A bug in the code that reads hostile data, or too much of that data for the memory limit. Only Windows limits the proxy's memory, to 256 MiB. It refuses memory past the limit, and the program may then hang.

The probability is a guess. A trial on Windows ran a stand-in proxy that took memory until Windows refused it, and then hung.

## Prevention

None.

## Detection

For the memory limit, the error has `the workload proxy took more memory than it may, so it was ended`. After another end, the reason is what broke with the proxy, such as `read the container's exit`, and the message doesn't mention the proxy.

## Handling

### What afakt does

The supervisor destroys the virtual machine and ends the workload. On Windows, it watches the proxy's job object, and ends a proxy that asked for more memory than the limit.

### What to do

Create a new workload. If the memory limit ended the proxy again, report what the workload's programs sent over the network.

### Not built yet

The instance doesn't get the state `Lost` yet. After that, a step in the plan gives the workload [30 seconds for a new connection](../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection), with a new proxy.
