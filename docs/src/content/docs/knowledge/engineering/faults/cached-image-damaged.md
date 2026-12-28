---
type: Fault
title: Something damages the saved image
description: A downloaded part of an image is incomplete or was changed.
x-afakt-id: 01maff46vbefmt8y00hx13vpgs
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestSavedDamage"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestDamaged"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestDamagedReadOnlyPartial"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestReplaceEntryWithOpenReader"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestPublishRetry"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/cache.go
    names: [give, verify, download, preparePartial]
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [place, fetch]
---

# Something damages the saved image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 2 | 1 | 2 | Reproduced | Stand in |

afakt keeps downloaded images between workloads. A failing disk or another program can damage a downloaded part, or cut it short. The disk that afakt makes from those parts has [a page of its own](image-disk-damaged.md).

## Effect

`create` or `run` downloads the damaged part again, so it takes longer.

A named worker can't do that with [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image), because it takes that one only from its computer's cache. Each agent launch from a damaged copy fails until somebody copies the image again, so severity is 2.

## Cause

A failing disk, or another program that writes to the file. Probability is 1, a guess, because afakt puts a file in place only when it's complete. Reproduced at `579dec05` with a real workload, by changing 4 bytes of a download. The next `create` fetched it again. The cache tests also replace a damaged read-only entry and retry after a folder blocks a replacement.

## Prevention

`create` and `run` use the same image fetcher, which checks saved parts against their digests. The run path comes from reading the code.

## Detection

afakt compares each saved part with its digest before each use. The workload's log then has a line with `cached-image-damaged` and the digest, and another one after the new download. There's no such line if the disk returns a read error, or if the damage is in an unfinished download. A terminal shows the progress of the new download. For the private image, look in the server's log, because the server downloads the part.

A named worker doesn't write that line. Its log says `the image isn't in this computer's cache`.

## Handling

### What afakt does

`create` fetches the part again. Without a connection, it fails with the error of that download, such as `image-registry-unreachable`, and deletes the log.

After verification, afakt closes the file. It removes the damaged entry before moving the new part into place. If either operation fails, the verified part keeps its partial name, so the next fetch can use it once the path is clear.

A test damages a read-only partial download. The next fetch removes the part after verification fails. It downloads the part again from the start.

### What to do

For `create` and `run`, you don't have to do anything. If a named worker's copy of afakt's private image has the damage, [copy the image again](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker) from the server's Mac.

### Not built yet

Nothing.
