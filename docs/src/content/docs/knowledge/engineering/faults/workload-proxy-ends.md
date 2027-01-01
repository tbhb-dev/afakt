---
type: Fault
title: The workload proxy ends by itself
description: The process that reads a workload's guest ends or breaks its API with the supervisor while the workload runs.
x-afakt-id: 01mb3hdv35ev1a5h9r7rveabw1
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T13:00:45Z"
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
  - test: "internal/modules/workloads/internal/adapters/supervisor/fakeproxy_internal_test.go#TestABadMessageEndsTheInstance"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/disconnect_internal_test.go#TestTheSessionSaysWhyItEnded"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/proxyproc/links_windows_test.go#TestLimitMemory"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/session.go
    names: [follow, run, lost, disconnected]
  - file: internal/modules/workloads/internal/adapters/supervisor/messages.go
    names: [nextMessage, decodeMessage]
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
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 4 | 2 | 8, critical | Reproduced | Stand in |

The [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) has the guest's one connection and each connection to a site.

## Effect

Every connection of the workload ends at once, and so does the workload. Severity is 4, because people lose work that isn't on the workspace disk yet.

## Cause

A bug in the code that reads hostile data, or too much of that data for the memory limit. The proxy's sandbox on Linux also ends it on any system call that isn't in its list, such as one that a new Go release makes. A bug can also make the proxy send the supervisor a message outside [its fixed set](../../rfcs/0019-workload-trust-boundary/processes.md#information-from-the-supervisor), or one that breaks a size limit. Only Windows limits the proxy's memory, to 256 MiB. It refuses memory past the limit, and the program may then hang.

The probability is a guess. A trial on Windows ran a stand-in proxy that took memory until Windows refused it, and then hung.

## Prevention

None.

## Detection

The supervisor's log says why it ends the virtual machine. It has `the workload proxy ended` if the proxy ended, and `the workload proxy broke its API` if a message wasn't one of the set. For the memory limit, it also has `the workload proxy took more memory than it may, so it was ended`.

The end of the guest's connection doesn't end the proxy, so the log has [the reason for that end](guest-connection-breaks.md#detection).

## Handling

### What afakt does

The supervisor ends the virtual machine, and the instance ends as `lost`. It kills a proxy that broke its API. An exit code that the proxy had sent before still counts.

Windows also limits the proxy's memory. There, the supervisor watches the proxy's job object. It ends a proxy that asked for more.

The proxy's own lines go into the supervisor's log up to 8 MiB. Then the log says once that `the rest is dropped`, and the workload runs on.

### What to do

Start the workload again. Anything that didn't reach the workspace disk is gone. If the memory limit ended the proxy again, report what the workload's programs sent over the network.

### Not built yet

The plan gives the workload [30 seconds for a new connection](../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection), with a new proxy, in a later step.
