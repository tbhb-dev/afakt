---
type: Fault
title: Something damages the blank workspace disk
description: The file that every new workspace is copied from holds something that isn't a file system.
x-afakt-id: 01maff46vaem9vg0mewrh69dvn
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 2
x-afakt-fault-detection: 1
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: low
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/disks_darwin_test.go#TestDamagedDiskRefused"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks_darwin.go
    names: [checkDisk, PrepareDisks]
---

# Something damages the blank workspace disk

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Low | 3 | 2 | 1 | Assumed | Stand in |

Every workload's `/workspace` starts as a copy of one disk file. Something can write to that file and damage it.

## Effect

No new workload starts until someone moves the file aside. Severity is 3.

## Cause

Something other than afakt writes to the file. Workloads only ever write to their own copies. Occurrence is 2, a guess.

## Prevention

afakt creates the file whole, or not at all.

## Detection

`create` checks the file each time and names it in the error.

## Handling

### What afakt does

`create` refuses to go on. It leaves the file alone.

### What to do

Move the file aside. The next `create` makes a new one.

### Not built yet

Nothing.
