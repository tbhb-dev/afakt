---
type: Architecture
title: Failure and cancellation
description: How a failure or a request to stop affects work in progress.
x-afakt-id: 01mb6k6zabf4qvsrjsd2txvvg7
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Failure and cancellation, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Failure and cancellation

A builder returns an invalid result. The interpreter can start another attempt in the same visit. A check returns a valid verdict that rejects a patch. The workflow can take the [repair route](control-flow.mdx) and visit the builder again. A worker loses a reply after launching an agent. The service may still be running the original task.

## Who retries?

The interpreter manages step retries. Authors control how long a retry remains eligible. Keep the [logical attempts](dynamic-semantics.mdx) visible to expressions and record their inputs, results, and errors. Use a durable Temporal timer for backoff.

The operation contract determines when the runtime can use Temporal Activity retries. A delivery retry should recover the same invocation. If the service can't confirm whether a launch took effect, preserve the uncertainty. What evidence would permit a new launch?

## What repeats after a failure?

Choose the smallest operation that can safely recover the missing result. The [step lifecycle](dynamic-semantics.mdx#step-lifecycle) currently models one author control for execution attempts. The narrower boundaries below are proposals for the contracts of services and adapters.

| Boundary | What can repeat | What stays fixed |
| --- | --- | --- |
| Delivery | Recover the response to the same invocation | Invocation identity and arguments |
| Input staging | Fetch the pinned version again | Visit input and intended attempt |
| Execution | Start a new attempt when the retry policy permits it | Visit identity and bound input |
| Output collection | Resume an upload or look up its receipt | Producing attempt, retained bytes and write identity |
| Notification | Deliver the recorded outcome to the observer again | Settled visit and notification identity |

A failed transfer can resume only while the source still exists. If a build finished and its upload reply went missing, look up the write first. If the worker also lost the only copy of the patch, the adapter cannot recreate it by retrying the upload. Starting another build needs an explicit decision about the earlier effects.

A binding that fails on the same fixed input has no reason to succeed on an identical retry. A repair route can supply new input on a new visit. Retrying a whole scope could also repeat successful sibling steps.

Which limits should authors control? Try a call with three attempts and two deliveries per attempt. Six deliveries are possible. Record each count separately and check the remaining time before starting more work. Should a pending receipt lookup continue after the deadline for new attempts?

## A worker returns a day later

This proposed policy counts the first attempt toward the limit. The example measures elapsed time from the first attempt's start. The field names, clock origin, and defaults remain open.

```jsonc
{
  "retry": {
    "maxAttempts": 3,
    "maxElapsedTime": "1h",
    "when": "error.retryable",
    "backoff": { "initial": "5m", "multiplier": 2, "maximum": "15m" }
  }
}
```

| Time | Transition |
| --- | --- |
| Noon | Attempt one starts and fails. The error permits a retry. |
| 12:01 | The worker stops. |
| 12:05 | The backoff ends. Attempt two becomes eligible. |
| 13:00 | The retry window closes. |
| Noon the next day | A replacement worker resumes the visit and takes the exhaustion route. Only one attempt ran. |

Record the earliest retry time (`retryNotBefore`) and any cutoff (`retryDeadline`) across recovery. In this proposal a retry can start at the earliest time and must start before the cutoff. Without a cutoff, consider one overdue retry when the worker resumes. Recheck cancellation and the guard. Refresh external evidence through an explicit operation if the decision needs current facts.

What if the interpreter schedules work at 12:59 and an Activity worker picks it up tomorrow? A scheduling check alone can't enforce a start deadline. A completion deadline raises a further question about work already in progress. Which of these promises should an author be able to request?

## What remains after a stop?

Cancel a group while one child writes to a workspace. The child acknowledges cancellation. Can a detached writer still overwrite the next user's files? Require evidence of release before reuse. If cleanup fails, preserve the original outcome, the cleanup errors, and any work left to undo.

A service may receive a write after a pull request closes and reopens. Checking that the pull request is open can admit the old write. Can the service [check the original generation](extensions.md) when it commits? The interpreter can stop issuing new attempts while earlier effects remain uncertain.
