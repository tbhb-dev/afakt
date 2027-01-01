---
type: Fault
title: The workload proxy can't dial a server on its own computer
description: On Windows, the sandbox refuses the workload proxy a connection of its own to a server on the same computer, so only a socket from the supervisor gets it there.
x-afakt-id: 01mb6c4np6ey2s22nzqyjxnfmm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T15:45:00Z"
x-afakt-fault-step: connect
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/windows/proxysandbox/refusals_windows_test.go#TestSandboxRefusesTheSupervisor"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/proxyproc/sandbox_windows_test.go#TestHandoverToTheSandbox"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/server.go
    names: [connect, dial]
  - file: internal/modules/workloads/internal/osdrivers/proxyproc/links_windows.go
    names: [SocketFile]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The workload proxy can't dial a server on its own computer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

For its [connection to the server](../../rfcs/0019-workload-trust-boundary/processes.md#the-socket-of-the-proxy-server-connection), the supervisor dials over TCP. It then passes the open socket to the workload proxy in its sandbox.

## Effect

**On Windows, the proxy can't open a connection of its own to a server on the same computer.** Only a socket from the supervisor gets it there. Without one, model requests fail. Severity is 3.

## Cause

The sandbox refuses the proxy its own loopback connections and the person's files, so it can't use the server's Unix socket either.

The supervisor isn't in the sandbox. It dials the server's address over TCP, also one on loopback, and passes on the connected socket. On Windows 11, a stand-in for the proxy in its sandbox got a TCP socket connected on loopback that way, and data went over it.

People often start with one computer, so probability is 3, a guess.

## Prevention

None.

## Detection

No workload starts on Windows yet, so nobody sees it there. The supervisor's log is to have `connect to the server` if it can't dial.

## Handling

### What afakt does

The supervisor dials again, with a longer wait each time.

### What to do

Nothing yet, because no workload starts on Windows.

### Not built yet

No program gives the supervisor the server's address yet, so it passes no server socket outside tests. The proxy's model requests still go to the server's Unix socket, and not over a passed one. Nobody has tried a real server and proxy on one Windows computer. For that case, the server still lacks a named pipe to listen on ([tbhb-dev/afakt#3259](https://github.com/tbhb-dev/afakt/issues/3259)).
