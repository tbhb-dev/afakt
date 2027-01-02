---
type: Fault
title: Something damages an image's disk in the cache
description: Every new workload with that image fails to start, or programs in it fail, until someone deletes the disk.
x-afakt-id: 01mam1k402ejebz8fjjvq7j3pj
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [guest-boot-fails.md]
x-afakt-code:
  - file: internal/adapter/outbound/imagedisk/image.go
    names: [Image]
  - file: internal/adapter/outbound/vmprovider/launch.go
    names: [imageDisk]
---

# Something damages an image's disk in the cache

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 3 | 1 | 3 | Reproduced | No |

afakt makes a disk from the downloaded parts of an image, and keeps it in the cache's `images` folder. All workloads with that image read the same file. A failing disk or another program can damage it.

## Effect

New workloads with that image don't start, or programs in them fail. Another try has the same result. Severity is 3, because a person has to find the file and delete it.

## Cause

A failing disk, or another program that writes to the file. Probability is 1, a guess, because the file is read-only, and afakt puts it in place only when it's complete. A real workload reproduced the harm at `579dec05`. At `8b067635d`, a test changed 4 bytes of such a disk and then cut it to nothing. Each time, afakt used it again without an error.

## Prevention

None. afakt checks [the downloads](cached-image-damaged.md) each time, but of this disk only that it's there.

## Detection

None from `create`, if the damage is somewhere in the files. If the guest can't mount the disk, the error has `mount the image disk`. Both come from reading the code, and neither one points to the cache.

## Handling

### What afakt does

It uses the damaged disk for each new workload with that image.

### What to do

1. Copy your files out of the workloads with that image. `delete` removes `/workspace`, and nothing brings it back. For an `exited` or `lost` workload, [copy its work disk](main-process-ends-first.md#what-to-do).
2. Delete those workloads with `afakt workload delete --local ID`.
3. Delete the files in the cache's `images` folder at a time when no workload is starting. On a Mac, that's `~/Library/Caches/dev.afakt/images/`. On Linux, it's `$XDG_CACHE_HOME/afakt/images/`, by default `~/.cache/afakt/images/`. The next `create` makes them again.

### Not built yet

Nobody has decided how afakt should check this disk.
