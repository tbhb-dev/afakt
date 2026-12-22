---
type: Fault
title: Something ends a create partway
description: The command ends before it can clean up, and leaves a folder and a partial download behind.
x-afakt-id: 01maff46vce7dbebck1enc7bkt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 2
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: low
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [spawn, liveSupervisor]
  - file: internal/adapter/outbound/vmprovider/discover_darwin.go
    names: [inspect]
---

# Something ends a create partway

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Low | 2 | 3 | 5 | Read in code | No |

Ctrl-C cleans up after itself. A `create` that's killed outright, or cut off by a power loss, can't.

## Effect

The workload's folder stays on the disk until someone deletes it, and so does a partial download. Severity is 2.

## Cause

`kill -9`, a crash or a power loss during `create`. The occurrence score is a guess, because nobody has counted.

## Prevention

None.

## Detection

None. `create` ended before it printed the workload's ID, and afakt can't list workloads yet.

## Handling

### What afakt does

Nothing.

### What to do

Look in the `local` folder of the state folder for one that belongs to no workload you know, and delete it.

### Not built yet

The plan has `list` and `prune`, which would show and remove such folders.
