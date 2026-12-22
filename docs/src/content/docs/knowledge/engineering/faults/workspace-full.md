---
type: Fault
title: A workload's workspace fills up
description: Work in /workspace needs more than its 2 GiB disk holds.
x-afakt-id: 01maff46v6eh8svd10ff496jhk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks_darwin.go
    names: [diskSize]
---

# A workload's workspace fills up

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Medium | 3 | 3 | 5 | Read in code | No |

`/workspace` holds 2 GiB, and there's no option for a larger one. The [system disk](system-disk-full.md) is a separate one.

## Effect

Programs in the workload fail to write. Work stops until someone deletes files. Severity is 3.

## Cause

A large repository or build. How often work needs more is a guess.

## Prevention

None.

## Detection

None from afakt. The program that failed to write reports it.

## Handling

### What afakt does

Nothing. The workload still takes commands.

### What to do

Delete files in the workload.

### Not built yet

The plan has a setting for the size of a workspace.
