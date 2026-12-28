---
type: Fault
title: Something damages the saved image
description: A downloaded part of an image is incomplete or was changed.
x-afakt-id: 01maff46vbefmt8y00hx13vpgs
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 1
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestSavedDamage"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestDamaged"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestDamagedReadOnlyPartial"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestPublishRetry"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestHalfWrittenFolder"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestSupervisorRefusesIncompleteFolder"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/cache.go
    names: [Place, download]
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [place, fetch]
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [prepareAssets, finished]
---

# Something damages the saved image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 1 | 1 | 1 | Reproduced | Stand in |

afakt keeps downloaded images between workloads. A failing disk or another program can damage a downloaded part, or cut it short. The disk that afakt makes from those parts has [a page of its own](image-disk-damaged.md).

## Effect

`create` or `run` downloads the damaged part again, so it takes longer. Severity is 1.

## Cause

A failing disk, or another program that writes to the file. Probability is 1, a guess, because afakt puts a file in place only when it's complete. Reproduced at `579dec05` with a real workload, by changing 4 bytes of a download. The next `create` fetched it again. The cache tests also replace a damaged read-only entry and retry after a folder blocks a replacement.

## Prevention

`create` and `run` use the same image fetcher, which checks saved parts against their digests. The run path comes from reading the code.

## Detection

afakt compares each saved part with its digest before each use. The workload's log then has a line with `cached-image-damaged` and the digest, and another one after the new download. A terminal shows the progress of that download.

## Handling

### What afakt does

`create` fetches the part again. Without a connection, it fails with the error of that download, such as `image-registry-unreachable`, and deletes the log.

After verification, afakt closes the file. It removes the damaged entry before moving the new part into place. If either operation fails, the verified part keeps its partial name, so the next fetch can use it once the path is clear.

A test damages a read-only partial download. The next fetch removes the part after verification fails. It downloads the part again from the start.

### What to do

You don't have to do anything.

### Not built yet

Nothing.
