---
type: Fault
title: The workload proxy's connection needs a server on another computer
description: On Windows, the workload proxy can't use a server that runs on the same computer, so the server has to run on another one.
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

# The workload proxy's connection needs a server on another computer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

For its [connection to the server](../../rfcs/0019-workload-trust-boundary/processes.md#the-socket-of-the-proxy-server-connection), the supervisor dials over TCP. It then passes the open socket to the workload proxy in its sandbox.

## Effect

**On Windows, the server has to run on another computer.** With a server on the same computer, the proxy has no connection to it, so model requests fail. Severity is 3.

## Cause

The sandbox refuses the proxy loopback connections and every file, so it can't use the server's Unix socket either. afakt doesn't support a server on the same Windows computer ([tbhb-dev/afakt#3259](https://github.com/tbhb-dev/afakt/issues/3259)). People often start with one computer, so probability is 3, a guess.

## Prevention

None.

## Detection

No workload starts on Windows yet, so nobody sees it there. The supervisor's log is to have `connect to the server` if it can't dial.

## Handling

### What afakt does

The supervisor dials again, with a longer wait each time.

### What to do

Run the server on another computer.

### Not built yet

The server doesn't listen on a named pipe for a proxy on its own computer. No program gives the supervisor the server's address yet, so it passes no server socket outside tests.
