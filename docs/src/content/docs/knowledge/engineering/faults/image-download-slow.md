---
type: Fault
title: The image download is too slow
description: A download takes a long time, or stops and fails the create.
x-afakt-id: 01maff46v6e04st7rhdtmpfez4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestDownloadGoesOn"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestDownloadAnySequence"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageStoppedRegistry"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSlowRegistry"
    shows: stand-in
  - test: "internal/support/faults/http_test.go#TestSilence"
    shows: stand-in
  - test: "internal/bootstrap/worker/boottest/retention_test.go#TestBootOutlastsDownload"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [download-held-by-another.md]
x-afakt-code:
  - file: internal/support/faults/http.go
    names: [RoundTrip, ErrSilent]
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [silenceLimit, DownloadLimit, place, body]
  - file: internal/adapter/outbound/vmimage/progress.go
    names: [transfer]
  - file: internal/workflow/workload.go
    names: [WorkloadCreate]
---

# The image download is too slow

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 2 | 2 | 4 | Read in code | Stand in |

On a slow connection, `create` and `run` take a long time. It goes on for as long as bytes arrive, for up to 6 hours for each part of an image. If none arrive for 30 seconds, or the connection breaks, afakt tries again.

## Effect

The workload starts late. If the download stops, the caller has to start the workload again. Another `create` that needs the same image [waits](download-held-by-another.md). Severity is 2.

## Cause

A slow connection or a slow registry. Nobody has counted how often this happens, so probability is a guess.

## Prevention

Later workloads reuse what's already downloaded, and download only what a new version changes.

## Detection

A terminal shows the progress of each download. The `run` caller with redirected standard error doesn't see progress. This comes from reading the code. A download that stops three times fails with the error `image-download-slow`. The message has the registry and the reason, such as `the transfer ended early` or `no data arrived within the time limit`.

## Handling

### What afakt does

It waits for a slow download. After 30 seconds of silence or a broken connection, `create` and `run` try again, with at most three tries for each part. Each one goes on from the bytes that are there, if the registry can send the rest alone. After the third, the command fails and keeps the partial file, and the next `create` continues it. A worker's create allows 7 hours for the whole boot, so one download can take its 6 hours. All parts of the images and all attempts share that time. After a failed download, it doesn't try again. Another attempt, such as after a worker that dies, gets what's left of the time.

If a later try works, the workload's log has a line for the start of the fault and one for its end. A failed `create` deletes that log.

### What to do

Wait, or cancel with Ctrl-C and try again on a faster connection.

### Not built yet

A registry that sends one byte at a time can hold a `create` for 6 hours for each part, unless someone cancels it. A worker's create ends after 7 hours.
