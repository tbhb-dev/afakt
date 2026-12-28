---
type: Fault
title: The image download is too slow
description: A download takes a long time, or stops and fails the create.
x-afakt-id: 01maff46v6e04st7rhdtmpfez4
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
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
  - file: internal/adapter/outbound/vmimage/private.go
    names: [failure]
  - file: internal/workflow/activities/agent.go
    names: [agentTimeout, RunHarness]
  - file: internal/bootstrap/server/run.go
    names: [privateImage]
  - file: internal/adapter/inbound/httpapi/imagepulls.go
    names: [imagePullLimit]
---

# The image download is too slow

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Retry | 2 | 2 | 4 | Read in code | Stand in |

On a slow connection, `create` and `run` take a long time. It goes on for as long as bytes arrive, for up to 6 hours for each part of an image. If none arrive for 30 seconds, or the connection breaks, afakt tries again.

## Effect

The workload starts late. If the download stops, the caller has to start the workload again. Another `create` that needs the same image [waits](download-held-by-another.md). Severity is 2.

## Cause

A slow connection or a slow registry. Nobody has counted how often this happens, so probability is a guess.

## Prevention

Later workloads reuse what's already downloaded, and download only what a new version changes.

## Detection

When standard error is a terminal or a file, `create` and `run` show the progress in a line that starts with `Fetching images:`. A person at a terminal sees it count up. [Otherwise](../../../manual/reference/commands/afakt/afakt-workload-create.1.md), there's one whole line at the start and one at the end. During a slow download, only the first is there for a long time. A worker writes the same two lines to its standard error, if that's a terminal or a file, such as `worker.err.log` on a Mac. Through a pipe, there's no line. For afakt's private image, the line is `The afakt server is downloading the image.`, without any progress.

A download that stops three times fails with the error `image-download-slow`. The message has the registry and the reason, such as `the transfer ended early` or `no data arrived within the time limit`. A worker's log has `agent workload didn't start` with this error, also when the launch runs out of time during the download.

For afakt's private image, the server's `POST /api/v1/image-pulls` answers `image-pull-failed` after a download that stops three times. `create` and `run` show that code, and the server's log has `image-pull-failed: the transfer was interrupted or damaged`. A pull has 30 minutes. After that, the answer is status 504, for a timeout, and the server's log has `pull the private image (the cause may hold private data)`.

## Handling

### What afakt does

It waits for a slow download. After 30 seconds of silence or a broken connection, `create` and `run` try again, with at most three tries for each part. Each one goes on from the bytes that are there, if the registry can send the rest alone. After the third, the command fails and keeps the partial file, and the next `create` continues it, unless another `create` or `run` has cleaned the cache since then.

If a later try works, the workload's log has a line for the start of the fault and one for its end. A failed `create` deletes that log.

An agent launch on a worker has only 5 minutes, and downloading the VM image counts. When they pass, the launch ends as `timed-out` with `time-limit`. A download that fails three times ends it sooner, as `failed` with `workload-not-started`. Either way, the worker doesn't start it again. A pull of the private image has 30 minutes in total.

### What to do

Wait, or cancel with Ctrl-C and try again on a faster connection.

If an agent launch failed, download the VM image on the worker's computer first. As the worker's user, with the same version of afakt, run `afakt workload run --local --rm -- true`. It starts a small workload, and the VM image stays in the cache. Then submit the launch again.

### Not built yet

Nobody has decided whether afakt should stop a download that's far too slow. A registry that sends one byte at a time can hold a `create` for 6 hours for each part, unless someone cancels it.
