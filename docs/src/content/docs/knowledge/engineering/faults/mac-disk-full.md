---
type: Fault
title: The Mac's disk fills up
description: Workload disks grow as they fill, and the Mac runs out of space while workloads are running.
x-afakt-id: 01maff46v6f80v7nf6fh6dtjx7
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-23T17:03:36Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks_darwin.go
    names: [createDisk, diskSize]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [clone]
---

# The Mac's disk fills up

| Area | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| Workloads | None | 4 | 2 | 8, critical | Assumed | No |

Each workload has two disks that can grow to 2 GiB each. They take space on the Mac only as they fill, so the Mac can run out while workloads are running.

## Effect

Writes inside the guest fail, and that may damage its file system. Severity is 4 because people can lose work. Nobody has tested what the guest does. The run-specific cause comes from reading the code.

## Cause

Disks of old and running workloads, or anything else that fills the Mac. A workload that ended keeps its disks until someone deletes it, unless `run --rm` removed them. A full disk can also prevent the supervisor from [recording the exit status](exit-record-unwritable.md). The probability is a guess, because nobody has counted.

## Prevention

None. `create` doesn't check how much space the disk has left.

## Detection

None from afakt. macOS warns when space runs low.

## Handling

### What afakt does

Nothing.

### What to do

Free some space, or delete workloads that you don't need. `afakt workload list --local` shows them, and the ones that are `lost` still take space.

### Not built yet

The plan has an alarm for low space on a worker's computer, before the disk is full. The plan has `prune` for local workloads, which removes old ones. Nobody has decided whether `create` should check for space.
