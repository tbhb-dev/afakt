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
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSlowRegistry"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/failure_test.go#TestSilence"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [download-held-by-another.md]
x-afakt-code:
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [RoundTrip, ErrSilent]
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [silenceLimit]
  - file: internal/workflow/workload.go
    names: [WorkloadCreate]
---

# The image download is too slow

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 2 | 2 | 4 | Read in code | Stand in |

On a slow connection, `create` and `run` take a long time. It goes on for as long as bytes arrive, and fails when none arrive for 30 seconds.

## Effect

The workload starts late. If the download stops, the caller has to start the workload again. Another `create` that needs the same image [waits](download-held-by-another.md). Severity is 2.

## Cause

A slow connection or a slow registry. Nobody has counted how often this happens, so probability is a guess.

## Prevention

Later workloads reuse what's already downloaded, and download only what a new version changes.

## Detection

A terminal shows the progress of each download. The `run` caller with redirected standard error doesn't see progress. This comes from reading the code. A stopped download fails with `no data arrived within the time limit`.

## Handling

### What afakt does

It waits for a slow download. After 30 seconds of silence, `create` or `run` fails and keeps the partial file, and the next `create` continues it. A worker's create allows 2 hours for each attempt.

### What to do

Wait, or cancel with Ctrl-C and try again on a faster connection.

### Not built yet

A registry that sends one byte at a time can hold a `create` until someone cancels it.
