---
type: Fault
title: Another create is downloading the same image
description: A create waits without a word, because another one that has stopped or is slow is fetching the same image.
x-afakt-id: 01mam1k3zjf1krera9hbe7sx53
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestWaitEnds"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/cache_test.go#TestTakeOver"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/cache.go
    names: [download]
  - file: internal/driver/files/portable.go
    names: [Poll]
---

# Another create is downloading the same image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

Only one `create` or `run` at a time downloads a part of an image. Any other one that needs the same part waits for it, for as long as the first one exists, but no longer than 6 hours.

## Effect

The workload doesn't start, and the command looks as if it hangs. Severity is 2, because it can wait until a person finds the other process.

## Cause

Someone suspended the first command with Ctrl-Z, or [its download is slow](image-download-slow.md). Real commands reproduced it at `579dec05`. At `8b067635d`, a suspended process held the lock of a download. A second download of the same part didn't start in 45 seconds. It finished at once when that process ended. How often this happens is a guess.

## Prevention

None. If the first command ends or crashes, the system releases its lock.

## Detection

None. The waiting command doesn't say that it waits, or for what.

## Handling

### What afakt does

It tries the download's lock every 20 milliseconds. Once it has the lock, it uses what the first command downloaded, or resumes the partial download. When the caller's deadline ends, the wait returns its context error. Cache cleanup takes the cache's exclusive lock before it removes partial downloads and their lock files.

### What to do

Look for another `create` or `run` with `ps aux | grep 'afakt workload'`. Continue a suspended one with `fg` in its terminal, or end it. To stop waiting, press Ctrl-C.

### Not built yet

Nobody has decided whether `create` should say that it's waiting, or stop sooner.
