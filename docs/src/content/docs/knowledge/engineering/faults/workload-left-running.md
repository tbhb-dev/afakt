---
type: Fault
title: Someone leaves a workload running
description: Nobody uses a workload anymore, or its ID is lost, and it keeps its memory and disk.
x-afakt-id: 01maff46vbexhrhfshxan2pd9j
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 2
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: low
x-afakt-tests: []
x-afakt-relations:
  can-cause: [mac-memory-short.md, mac-disk-full.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [Create, find]
---

# Someone leaves a workload running

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Low | 2 | 3 | 5 | Read in code | No |

`create` prints the workload's ID once, and the workload runs until someone deletes it. Nobody may remember to.

## Effect

It uses memory until the Mac restarts, and disk space until someone deletes it. Severity is 2.

## Cause

A closed terminal, a script that ends before its cleanup, or an agent that doesn't clean up. The occurrence score is a guess, because nobody has counted.

## Prevention

None. The manual page says to keep the ID.

## Detection

None.

## Handling

### What afakt does

Nothing.

### What to do

Find the ID in the `spec` file in the workload's folder, then run `delete`.

### Not built yet

The plan has `list` and `prune`, a limit on how long a workload lives, and a timeout for an idle one.
