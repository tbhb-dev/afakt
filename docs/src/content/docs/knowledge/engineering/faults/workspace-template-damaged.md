---
type: Fault
title: Something damages the blank workspace disk
description: The file that every new workspace is copied from holds something that isn't a file system.
x-afakt-id: 01maff46vaem9vg0mewrh69dvn
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: assumed
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/disks_test.go#TestDamagedDiskRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [checkDisk, PrepareDisks]
---

# Something damages the blank workspace disk

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 1 | 2 | Assumed | Stand in |

Every workload's `/workspace` starts as a copy of one disk file, whether `create` or `run` starts it. This comes from reading the code. Something can write to that file and damage it.

## Effect

No new workload starts until someone moves the file aside. Severity is 2.

## Cause

Something other than afakt writes to the file. Workloads only ever write to their own copies. Probability is 1, a guess.

## Prevention

afakt creates the file whole, or not at all.

## Detection

`create` checks the file each time. The error names it and says `it holds data but no ext4 superblock. afakt will not format it: move it aside to get an empty disk`.

## Handling

### What afakt does

`create` refuses to go on. It leaves the file alone.

### What to do

Move the file aside. The next `create` makes a new one.

### Not built yet

Nothing.
