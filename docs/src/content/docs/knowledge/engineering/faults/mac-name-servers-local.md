---
type: Fault
title: The Mac's only name servers are on the Mac
description: A Mac whose name servers all run on the Mac itself can't start a workload, because the proxy's sandbox can't reach them.
x-afakt-id: 01mb5bh586fqatannz7fpktn6a
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T06:15:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/macos/proxysandbox/tries_internal_test.go#TestReachable"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/macos/proxysandbox/profile.go
    names: [Reachable]
  - file: internal/modules/workloads/afaktworkloadproxy/module.go
    names: [sites]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The Mac's only name servers are on the Mac

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

The workload proxy asks the name servers that `/etc/resolv.conf` lists. Its sandbox on macOS keeps it from every address of the Mac, so it can't ask a name server that runs there.

## Effect

The workload doesn't start. Nobody loses work, because the container hasn't started. Severity is 2.

## Cause

The Mac sends each lookup to a program on the Mac, such as a local DNS filter or cache, and lists no other name server. The probability is a guess.

## Prevention

None.

## Detection

The start fails. The supervisor's log has `the only name servers of this Mac are on the Mac itself`.

## Handling

### What afakt does

The proxy ends before it reads from the guest. It never asks another name server than the listed ones.

### What to do

Add a name server on another computer to the Mac's network settings, or stop the program that answers on the Mac.

### Not built yet

Nothing.
