---
type: Fault
title: A worker can't prepare an instance
description: The worker refuses the reservation with a reason, and the instance fails or waits for another try.
x-afakt-id: 01mb1yqwrhfn4t9ndzc1bsgkbz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T22:30:00Z"
x-afakt-fault-step: prepare
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestStore"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/refusal.go
    names: [Refuse, refuse, withdrawFailed]
  - file: internal/adapter/inbound/supervisorlink/claim.go
    names: [refusal]
  - file: internal/domain/worker/refusal.go
    names: [Permanent, RetryDelay, CleanText]
---

# A worker can't prepare an instance

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 2 | 2 | 4 | Reproduced | Stand in |

A worker has a reservation and can't get the instance ready, so it sends a reason in place of a claim. No route creates or reserves an instance yet, and no worker sends such a reason.

## Effect

The command doesn't run. With a reason that another try can get past, the instance waits. With `image-not-found` or `image-invalid`, it ends as `failed`. Severity is 2, because it costs no work or data.

## Cause

- The worker's disk is full.
- The registry doesn't answer, or says that the image doesn't exist.
- The image exists only in the cache of another worker.

Probability is 2, a guess.

## Prevention

Keep free space on the worker's disk, and check the image reference before you use it.

## Detection

None from the server's log. Reading the instance, with `GET /api/v1/workloads/{id}/starts/{start}` on `main`, shows it as `waiting` or `ended`, with `refusal`. That object has the worker's name, the reason (such as `disk-full`), the worker's text, and a count of failed tries. `retryAfter` says when the next try is due.

## Handling

### What afakt does

The server frees the room. For a reason that another try can get past, it withdraws the reservation and sets the next try a minute later. The delay doubles with each failure, up to ten minutes. A preparation that gets no further for two minutes counts the same way, with the reason `no-progress`.

### What to do

Read the reason and the worker's name from the instance, and fix that computer, for example by freeing disk space. For `image-not-found`, correct the image reference and start again.

### Not built yet

No scheduler places the waiting instance on another worker or tries it again, and no command shows an instance.
