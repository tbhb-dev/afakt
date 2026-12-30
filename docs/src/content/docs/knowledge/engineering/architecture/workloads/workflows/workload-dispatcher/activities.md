---
type: Architecture
title: Activities of the workload dispatcher
description: What the workload dispatcher calls, with the limits and retries of each activity.
x-afakt-id: 01mb12wmqyepaagtedp8exng6v
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Activities, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities of the workload dispatcher

This page lists what the [workload dispatcher](index.md) calls.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `AwaitPlacement` | Waits for a reservation, and returns the worker and the number. It can also return `withdrawn` or `ended` | It reads the row again |
| `AwaitClaim` | Waits for `claimed`, `withdrawn`, or `ended` | The same |
| `AwaitEnd` | Waits for the end of the instance | Also reads the row again |
| `StopRunner` (proposed) | Makes sure that no runner for the number is open. It terminates one through the Temporal client, without the worker's help | A runner that never started or has ended is fine |
| `ReturnToList` (proposed) | Changes `withdrawn` to `waiting` or `held`, unless somebody stopped the instance | The change no longer applies |

According to the design, the waiting activities send heartbeats. It doesn't give times. Every number below is a proposal.

| Activity | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| `AwaitPlacement`, `AwaitClaim`, `AwaitEnd` | 24 hours, after which the next try goes on | Every 10 seconds, timeout 1 minute | No limit |
| `StopRunner`, `ReturnToList` | 10 seconds | None | 1 minute in all, then [one try at a time](../../../fdir/workflows.md#after-the-last-try) |

**A wait has no limit on its tries or its total time,** as the [exception for waits](../../../fdir/workflows.md#the-rules-in-a-workflow) allows (proposed). An instance can wait for days for a free worker. The server's [alarm for a stuck queue](../../scheduling.md#failures) and the deadline of the workload are the limits.

Neither heartbeats nor these retries add to the history, so a day of waiting leaves only the start and the end of an activity there.
