---
type: Fault
title: A full disk fails the start of a virtual machine on Windows
description: The disk with the workloads has less room than the disks of a virtual machine take on Windows, where each disk takes its full size while it's attached.
x-afakt-id: 01mb5665f7ftv8qq47xk7403mk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T04:30:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/disks.go
    names: [storage, growDisk]
  - file: internal/modules/workloads/internal/osdrivers/vmfiles/vmfiles.go
    names: [Give, copyWhole, Release]
  - file: internal/modules/workloads/internal/adapters/vmprovider/managedrecords.go
    names: [Clean]
---

# A full disk fails the start of a virtual machine on Windows

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 3 | 6, critical | Read in code | No |

The [disks of a virtual machine](../architecture/workloads/windows-vmm.md#disks) take their full size on Windows while they're attached, 96 GiB for the workspace and scratch disks in their default sizes. The disk with the workloads has less room than that. No program starts a virtual machine on Windows yet.

## Effect

The workload doesn't start. Its files stay as they were. Severity is 2.

## Cause

The host needs room for each disk before the guest writes a byte. The workspace disks of ended instances stay. The worker shrinks each one to about what its guest wrote, so one keeps its full size, 32 GiB by default, only until then, or while the release fails. A later boot of a shrunk disk needs its full size again. Probability is 3, a guess.

## Prevention

A named worker takes no new workload with less than 10 GiB free. That's far less than one instance takes, so it doesn't prevent this.

## Detection

The supervisor's log ends with the message of Windows, `There is not enough space on the disk`.

## Handling

### What afakt does

It ends the start as failed and removes the copies that only this virtual machine would have had.

### What to do

Free space, for example by deleting ended workloads, or choose smaller disks with `--disk`.

### Not built yet

A check of the free space against the sizes of the disks.
