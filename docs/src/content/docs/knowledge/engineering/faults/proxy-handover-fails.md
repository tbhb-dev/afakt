---
type: Fault
title: The guest's connection doesn't get to the workload proxy
description: The supervisor accepts the guest's connection, but can't hand it over to the workload proxy.
x-afakt-id: 01mb3gktxspkctbpgkcfm26e7b
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T13:00:45Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The guest's connection doesn't get to the workload proxy

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

The workload proxy reads the guest's connection, and gets it from the supervisor in [a handover](../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-hands-over).

## Effect

The guest can't sign in, and the start of the workload fails. Nobody loses work, because the container hasn't started. Severity is 2.

## Cause

The system refuses to pass the socket on, such as at its limit of open files. Or the proxy ended before the connection arrived.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the supervisor destroy the virtual machine and end the start with an error that says which step failed. It never reads the connection itself.
