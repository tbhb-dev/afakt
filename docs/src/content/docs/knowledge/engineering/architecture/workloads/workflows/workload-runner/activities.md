---
type: Architecture
title: Activities of the workload runner
description: What the workload runner calls, with the limits and retries of each activity.
x-afakt-id: 01mb12wmr6ehz8x60kq7p3zeb4
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Activities, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities of the workload runner

This page lists what the [workload runner](index.md) calls.

## Activities

The design doesn't give the runner's activities, so these names are proposals.

| Activity (proposed) | What it does | If it runs twice |
| --- | --- | --- |
| `PrepareStart` | Checks the disk, downloads images | Downloads only what's missing |
| `ClaimStart` | Writes the number into the folder, and claims | The server gives the same answer |
| `SendRefusal` | Sends the reason why the preparation failed, and removes what it left | The server has the reason already, so nothing changes |
| `AwaitReported` | Waits, from the claim until the program has the server's answer to the end | It reads the folder again, and goes on waiting |

| Activity (proposed) | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| `PrepareStart` | 24 hours, because a download can be long | Every 10 seconds with the progress, timeout 1 minute | 3 |
| `ClaimStart`, `SendRefusal` | 10 seconds | None | 1 minute in all, then [one try at a time](../../../fdir/workflows.md#after-the-last-try) |
| `AwaitReported` | 24 hours, then the next try goes on | Every 10 seconds, timeout 1 minute | No limit |

All numbers in this table are proposals. The design's only limit for a preparation is on the server: two minutes without progress make it [withdraw the reservation](../../scheduling.md#failures).

**Only `AwaitReported` has no limit on its tries** (proposed), as the [exception for waits](../../../fdir/workflows.md#the-rules-in-a-workflow) allows. A limit would end the watch over a workload that still runs.

**A claim without an answer for a minute becomes a fault.** The runner reports it as `unresolved`, and then tries once every 30 seconds (proposed). It ends with the server's answer. If the server has withdrawn the reservation meanwhile, that answer is a refusal, and nothing boots.

**The room comes back only with a confirmed cleanup.** When the program knows the outcome but can't confirm the end of the virtual machine, it sends the outcome alone, and the instance stays `claimed` until the second message. It goes on trying at a slow, fixed interval, and reports the fault as `unresolved`, as for [work that has to finish](../../../fdir/workflows.md#after-the-last-try) (proposed).
