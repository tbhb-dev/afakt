---
type: Fault
title: The Mac runs short of memory
description: Running workloads need more memory than the Mac has, so everything on it slows down.
x-afakt-id: 01maff46v6fsa8dw6fymcwfcmp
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
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-relations:
  can-cause: [guest-stops-answering.md, guest-boot-fails.md, supervisor-crash.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [configuration, defaultMemory]
---

# The Mac runs short of memory

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Medium | 3 | 3 | 5 | Assumed | No |

Every workload can use up to 6 GiB of memory and 4 CPUs. `create` starts another one without counting those that already run.

## Effect

Every workload and program on the Mac slows down. Severity is 3. It can lead to worse, because afakt [turns off a guest that gets too slow](guest-stops-answering.md). Nobody has tested either.

## Cause

More workloads than the Mac has memory for, or other programs that need a lot of memory. The occurrence score is a guess, because nobody has counted.

## Prevention

None.

## Detection

None from afakt.

## Handling

### What afakt does

Nothing.

### What to do

Delete some workloads.

### Not built yet

Nobody has decided whether `create` should refuse when memory is short, or what a workload's default size should be.
