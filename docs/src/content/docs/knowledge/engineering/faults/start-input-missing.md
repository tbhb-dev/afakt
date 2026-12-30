---
type: Fault
title: The input of a claimed start doesn't arrive
description: A named worker downloads the input of a start before its boot, and the download fails or the server no longer has the input.
x-afakt-id: 01mb2vzen1fv4v5qwdcezdrpwk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T08:20:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/serverapi/starts_internal_test.go#TestInputDownload"
    shows: stand-in
  - test: "internal/app/workerreport/limits_internal_test.go#TestInputBeforeBoot"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/starts.go
    names: [boot, input, drop]
  - file: internal/adapter/outbound/serverapi/input.go
    names: [Input, whole]
---

# The input of a claimed start doesn't arrive

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 2 | 2 | 4 | Read in code | Stand in |

A named worker downloads the input of a claimed start before it boots. The download breaks off, or the server has lost the stored input. Nobody can create such a workload yet.

## Effect

The command doesn't run while the input is missing. Severity is 2 because work waits or has to start again.

## Cause

A broken link, a busy server, a full disk on the worker, or damage in the content store. Probability is 2, a guess.

## Prevention

The worker checks the size and the SHA-256 before it writes the file. A part of an input doesn't go to the command.

## Detection

The worker's log has `start not booted`, or `the input of a start is gone, so it ends`, with the start.

```text
start not booted
the input of a start is gone, so it ends
```

## Handling

### What afakt does

It downloads again with a growing pause, until the start's deadline or time to live is over. With the code `input-damaged` or `not-found`, the start fails with `input-unavailable`. No log line has a byte of the input.

### What to do

1. For a full disk, free space on the worker's computer.
2. For `input-unavailable`, create the work again with its input.

### Not built yet

Nothing.
