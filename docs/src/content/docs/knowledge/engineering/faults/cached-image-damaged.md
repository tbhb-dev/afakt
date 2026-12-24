---
type: Fault
title: Something damages the saved image
description: A downloaded part of an image on the Mac is incomplete or was changed.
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
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestDamaged"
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
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [prepareAssets, finished]
---

# Something damages the saved image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 1 | 1 | 1 | Reproduced | Stand in |

afakt keeps downloaded images between workloads. A failing disk or another program can damage a downloaded part, or cut it short. This page doesn't cover the disk that afakt makes from those parts and keeps in the cache's `images` folder. afakt doesn't check that one.

## Effect

`create` or `run` downloads the damaged part again, so it takes longer. Severity is 1. A damaged disk in the `images` folder does more harm: new workloads don't start, or programs in them fail.

## Cause

A failing disk, or another program that writes to the file. Probability is 1, a guess, because afakt puts a file in place only when it's complete. Reproduced at `579dec05` with a real workload, by changing 4 bytes of a download. The next `create` fetched it again.

## Prevention

`create` and `run` use the same image fetcher, which checks saved parts against their digests. The run path comes from reading the code.

## Detection

None. A terminal shows the progress of the new download.

## Handling

### What afakt does

`create` replaces the damaged part with a new download. Without a connection, it fails.

### What to do

You don't have to do anything about a damaged download. If new workloads don't start, or programs in them fail, delete the files in `~/Library/Caches/dev.afakt/images/` while no workload is running. The next `create` makes them again.

### Not built yet

Nothing.
