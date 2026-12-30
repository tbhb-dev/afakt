---
type: Fault
title: A workload waits for a person after a quarantine
description: A quarantine ends with the destroy of the virtual machine, and the server doesn't create another instance by itself.
x-afakt-id: 01mb27cd5yewv8y6tmb8820tdg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/store/records/lost.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A workload waits for a person after a quarantine

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

A [quarantine](../architecture/workloads/containment.md#quarantine) can end with the destroy of the virtual machine. The instance is then `Lost` with the reason `Quarantined`, and the workload is `Blocked`.

## Effect

The work of the workload stops until a person decides. Severity is 2, because the files are still there and a person can act.

## Cause

Somebody or something suspected an attacker in the workload. The probability is a guess.

## Prevention

None. The wait is on purpose, because an attacker may have written to the disks.

## Detection

None, because nothing can report it yet. The design shows the workload as `Blocked`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan waits until an operator allows the next instance or deletes the workload. Nobody has designed the command that allows it.
