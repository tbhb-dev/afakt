---
type: Fault
title: Another create is downloading the same image
description: A create waits without a word, because another one that has stopped or is slow is fetching the same image.
x-afakt-id: 01mam1k3zjf1krera9hbe7sx53
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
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
  - file: internal/driver/files/locks.go
    names: [Poll]
---

# Another create is downloading the same image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Retry | 2 | 2 | 4 | Reproduced | Stand in |

Only one `create` or `run` at a time downloads a part of an image. Any other one that needs the same part waits until the first one has it or ends, for up to 6 hours. A worker or a server on the same Mac uses the same downloads, so a command can also wait for one of them.

## Effect

The workload doesn't start, and the command looks as if it hangs. Severity is 2, because it can wait until a person finds the other process.

## Cause

Someone suspended the first command with Ctrl-Z, or [its download is slow](image-download-slow.md). Real commands reproduced it at `579dec05`. At `8b067635d`, a suspended process held the lock of a download. A second download of the same part didn't start in 45 seconds. It finished at once when that process ended. How often this happens is a guess.

## Prevention

None. If the first command ends or crashes, the system releases its lock.

## Detection

None at first, because the waiting command doesn't say that it waits, or for what. After 6 hours, it fails with the error `image-download-slow`, and the message has `lock: wait: context deadline exceeded`.

## Handling

### What afakt does

It tries the download's lock every 20 milliseconds. Once it has the lock, it uses what the first command downloaded, or resumes the partial download. After 6 hours, it gives up.

### What to do

Look for the other process with `ps aux | grep -E 'afakt workload|afakt-worker|afakt-server'`. A suspended one has a `T` in the `STAT` column. Continue it with `fg` in its terminal, or with `kill -CONT` and its process ID. If the download is only slow, wait. To stop waiting, press Ctrl-C in the command that waits.

Don't end a worker or a server for this, because that also ends its other work. Continue it if it's suspended, or else wait.

Don't end a `run` that has finished its download. That [stops its command](run-client-disconnects.md), and with `--rm` it also deletes the workload's files. Continue a suspended one first. If its `Fetching images` line then counts up, bring it to the foreground with `fg` and end it with Ctrl-C. A `run` that writes [whole lines](image-download-slow.md#detection) is still downloading if there's only the first of the two, so end it the same way. The waiting command continues the partial download. Without that line, wait.

### Not built yet

Nobody has decided whether `create` and `run` should say that they're waiting, or stop sooner. The error after 6 hours also blames a slow download, and not the other command.
