---
type: Fault
title: The Mac's disk fills up
description: Workload disks grow as they fill, and the Mac runs out of space while workloads are running.
x-afakt-id: 01maff46v6f80v7nf6fh6dtjx7
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [createDisk, diskSize]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [clone]
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [recordExit]
---

# The Mac's disk fills up

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

Each workload has two disks that can grow to 2 GiB each. They take space on the Mac only as they fill, so the Mac can run out while workloads are running.

## Effect

Writes inside the guest fail, and that may damage its file system. Severity is 4 because people can lose work. Nobody has tested what the guest does. The run-specific cause comes from reading the code.

## Cause

Disks of old and running workloads, saved images, which take up to 50 GB, or anything else that fills the Mac. A workload that ended keeps its disks until someone deletes it, unless `run --rm` removed them. The probability is a guess, because nobody has counted.

## Prevention

Little. `create` and `run` keep the saved images under 50 GB, but they don't check how much space the disk has left.

## Detection

None from afakt. macOS warns when space runs low. If a workload's main process ends while the disk is full, the supervisor logs `exit status not recorded` with the reason, and `list` and `view` still show the workload as `running` while its supervisor is alive. That doesn't apply to `run --rm`, which removes the workload. A missing permission on the workload's folder looks the same, except for the reason. This comes from reading the code at `a2ac80ed1`.

## Handling

### What afakt does

Nothing about the full disk. The supervisor saves the exit status of a main process in a new file, and then renames it into place in one step, so nobody reads half a status. If that fails, it logs the reason and doesn't try again. `run` gets the status from the guest and not from the file, so it can still return it. This comes from reading the code at `a2ac80ed1`.

### What to do

Free some space, or delete workloads that you don't need. `afakt workload list --local` shows them, and the ones that are `lost` still take space. Without any workloads left, you can also delete the saved images in `~/Library/Caches/dev.afakt/`. The next `create` downloads what it needs.

### Not built yet

The plan has an alarm for low space on a worker's computer, before the disk is full. The plan has `prune` for local workloads, which removes old ones. Nobody has decided whether `create` should check for space.
