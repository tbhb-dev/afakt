---
type: Fault
title: Windows compresses or encrypts the folder of a workload
description: Files that afakt makes take over the compression or encryption of their folder, and Windows attaches no such virtual disk.
x-afakt-id: 01mb566889frnb6bpga1vyp5m9
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T04:30:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/vmfiles/vmfiles_windows_test.go#TestGiveRefusesCompressedDisk"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/vmfiles/vmfiles_windows.go
    names: [check]
---

# Windows compresses or encrypts the folder of a workload

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Assumed | Stand in |

A person or a policy has turned on compression or encryption for the folder with the workloads, or for a folder above it. No program starts a virtual machine on Windows yet.

## Effect

No workload starts until someone turns it off. Severity is 2.

## Cause

A new file takes over both settings of its folder. Windows attaches [no virtual disk](../architecture/workloads/windows-vmm.md#disks) that's compressed or encrypted. Probability is 2, a guess.

## Prevention

Nothing.

## Detection

In the supervisor's log, the message has the file's name and `is sparse, compressed or encrypted, and Windows attaches no such disk`.

## Handling

### What afakt does

It refuses to boot before the virtual machine exists.

### What to do

Turn off compression and encryption for the folder, then delete the workload and create it again.

### Not built yet

afakt doesn't turn either off for its own files.
