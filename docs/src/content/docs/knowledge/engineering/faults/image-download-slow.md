---
type: Fault
title: The image download is too slow
description: The download doesn't finish within the time limit of a create, and the next try starts from nothing.
x-afakt-id: 01maff46v6e04st7rhdtmpfez4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestFetchDeadline"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchImages, fetchLimit, prepareAssets]
---

# The image download is too slow

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Medium | 3 | 3 | 2 | Read in code | Stand in |

`create` has 45 seconds to fetch everything it needs. On a slow connection, that isn't enough.

## Effect

No workload starts, and trying again doesn't help. Severity is 3.

## Cause

A slow connection or a slow registry. Nobody has measured how fast a connection has to be, so occurrence is a guess.

## Prevention

After the first download, later workloads reuse the virtual machine image. Each create fetches the container image again.

## Detection

`create` fails after 45 seconds. The error doesn't say that time ran out.

## Handling

### What afakt does

`create` fails and deletes what it downloaded.

### What to do

Try again on a faster connection.

### Not built yet

Nobody has decided on a longer limit, or on keeping a partial download.
