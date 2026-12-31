---
type: Fault
title: A Mac lists name servers only on itself
description: A Mac whose name servers all run on the Mac itself can't start a workload.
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

# A Mac lists name servers only on itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

The workload proxy sends its lookups to the servers in `/etc/resolv.conf`. On macOS, it doesn't ask one on the Mac itself, at a loopback address or at another address of the Mac. Its sandbox refuses only the loopback ones. The proxy leaves out the others with a check of its own.

## Effect

The workload doesn't start. Nobody loses work, because the container hasn't started. Severity is 2.

## Cause

A local DNS filter or cache answers for the Mac, and `/etc/resolv.conf` doesn't list a server elsewhere. The probability is a guess.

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
