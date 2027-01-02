---
type: Fault
title: A worker's cache lacks the private image
description: A named worker can't start an agent, because its computer doesn't have all parts of afakt's private image.
x-afakt-id: 01may1qjekevjv4bm9r3n2zkce
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T10:04:57Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPrivateImageRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchContainer, fetchCached]
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [ErrNotCached, notCached]
  - file: internal/app/agent/run.go
    names: [Launch, conclude]
---

# A worker's cache lacks the private image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

A named `afakt worker` starts agents from [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image). It takes that image only from its own computer's cache. It has no token for the registry, and doesn't ask the server for the image.

## Effect

The agent launch fails before a virtual machine starts, and so does every later launch with the same image on this worker. Launches with another image that's in the cache still work, and running workloads aren't affected. Severity is 2, because a person has to copy the image, without a loss.

## Cause

- Nobody has copied the image to the worker's host yet, such as after the release of a new one.
- Somebody copied only part of the `blobs` folder, or deleted the cache.
- The disk or another program damaged a part. The worker checks each one, and counts such a part as missing.
- afakt has cleaned the cache. Above 50 GB, it removes files that no workload uses, the oldest use first.

Probability is 3, a guess, because somebody has to copy each new image by hand. Reproduced at `3350c78a6` on a Mac with the committed test, which deletes one part of the image from the cache. The registry in the test is a stand-in.

## Prevention

None. The server doesn't check whether the worker has the image before it takes the launch.

## Detection

The launch's result only says `workload-not-started`. The worker's log has `agent workload didn't start`, and the reason in it says `the image isn't in this computer's cache`, with the folder, and `the cache doesn't have the whole image`.

## Handling

### What afakt does

The launch ends as `failed`, and the worker doesn't try it again. It stays ready for other launches.

### What to do

1. On the server's Mac, [run the image once](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) with the digest from the launch. This checks the signature, and downloads what's missing there.
2. If the worker is on another Mac or runs as another user, copy the whole folder `~/Library/Caches/dev.afakt/blobs` from the server's user to the same path in the home folder of the worker's user. If there's an old `blobs` folder, rename it first, while no launch is running. The files in it are read-only, so a plain copy can't replace them. This works only between Macs with the same processor type. Make sure that the copied folder belongs to the worker's user.
3. Send the request again, without a restart of the worker.
4. The renamed folder has every image that this worker had. Unless you still need an old private one that no other computer has, delete the folder once the launch works. The worker downloads public images again by itself.

Copy the folder only from the Mac that ran step 1, because the worker doesn't check the signature.

### Not built yet

The present `afakt worker` doesn't get this image through the server. [`afakt-worker-next` does](worker-image-download-fails.md).
