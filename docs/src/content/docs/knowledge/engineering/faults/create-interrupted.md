---
type: Fault
title: Something ends a create partway
description: The command ends before it can clean up, and leaves a folder and a partial download behind.
x-afakt-id: 01maff46vce7dbebck1enc7bkt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestRunDiscardsAbandoned"
    shows: stand-in
  - test: "internal/adapter/outbound/imagedisk/image_test.go#TestOpenRemovesOnlyStalePartialFolders"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [spawn, liveSupervisor]
  - file: internal/adapter/outbound/vmprovider/discover.go
    names: [inspect]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [discardAbandoned]
  - file: internal/adapter/outbound/imagedisk/publish.go
    names: [Open, Publish]
---

# Something ends a create partway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 1 | 2 | 2 | Reproduced | Stand in |

Ctrl-C cleans up after itself, and so does a `create` that fails before the supervisor starts, such as [on a full disk](mac-disk-full.md). A `create` or `run` killed outright during the image fetch, or cut off by a power loss, can't.

## Effect

The workload's folder stays on the disk until someone deletes it, or, after `run --rm`, until the next `run`. A partial download stays in the cache until the next `create` or `run`, which continues it or deletes it. With `create --repo`, ending the command during bundling or image download can also leave an `afakt-bundle-*` or `afakt-image-*` folder in the temporary folder. If `create` ends during the copy, the workload keeps running and its repository has no commit. Severity is 1.

## Cause

`kill -9`, a crash or a power loss during `create` or during the fetch of `run`. The original run change reproduced this during the fetch with `--rm`. After the supervisor starts, its lifetime pipe handles [a disconnected run](run-client-disconnects.md). The probability is a guess, because nobody has counted.

## Prevention

None.

## Detection

`create` ended before it printed the workload's ID, or `run` ended before it started the main process, but `list` shows the workload as `running` or `lost`. If `create` ended before it wrote the workload's record, `list` warns about the folder instead, with `local workload folder not listed`. For `create --repo` killed during the copy, the workload is `running` and `git log` in `/workspace` has no commit. afakt doesn't report partial downloads or leftover temporary folders. This comes from reading the code.

## Handling

### What afakt does

afakt can't clean up before a supervisor starts. The next `run` removes the folder that a `run --rm` left, if that run had already written the workload's record. The folder of a `create`, or of a `run` without `--rm`, stays.

If the command ends during an image disk build, it can leave a `.partial` folder beside the finished disks. The next command that opens the disk cache while no build holds its lock removes the folder. A test leaves a folder behind while a build holds the lock, then checks that a later open removes it.

### What to do

Run `afakt workload list --local`. Run `delete` for a workload that you don't recognize, and remove a folder that the warning shows by hand.

### Not built yet

The plan has `prune`, which would remove such folders.
