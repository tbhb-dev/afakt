---
type: Fault
title: Something damages the saved image
description: The copy of the virtual machine image on the Mac is incomplete or was changed.
x-afakt-id: 01maff46vbefmt8y00hx13vpgs
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 2
x-afakt-fault-detection: 2
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: low
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/images_darwin_test.go#TestCorruptCacheStopsLaunch"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestCachedArchiveVerification"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestHalfWrittenFolder"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestSupervisorRefusesIncompleteFolder"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.sh
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [prepareAssets, finished]
---

# Something damages the saved image

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Low | 3 | 2 | 2 | Assumed | Stand in |

afakt keeps the virtual machine image between workloads. A failing disk or another program can damage the saved copy, or cut it short.

## Effect

`create` fails once. Severity is 3. If afakt used the image anyway, a workload could misbehave in confusing ways.

## Cause

A failing disk, or another program that writes to the file. Occurrence is 2, a guess, because afakt puts a file in place only when it's complete.

## Prevention

`create` checks the saved image against the registry's digest each time.

## Detection

`create` refuses and names the image that failed.

## Handling

### What afakt does

`create` deletes the damaged copy and fails. The next `create` downloads it again.

### What to do

Run `create` again.

### Not built yet

Nothing.
