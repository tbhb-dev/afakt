---
type: Architecture
title: Workload dispatcher
description: The workflow in the server that follows one instance of a workload, from the wait for a worker to the outcome, with its states.
x-afakt-id: 01mb02p8vqe3va3hkbgm4zdxet
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload dispatcher

The [workload dispatcher](../../../../../terms/workload-dispatcher.md) follows one [instance](../../instances.md#workload-and-instance) of a workload. First it waits for a worker. There it starts the [workload runner](../workload-runner/index.md), and at the end it returns the outcome. It keeps nothing that isn't in the instance's row. The workflow isn't on `main` yet.

| | |
| --- | --- |
| Started by | A calling workflow as a child, the API server, or the server's [every-minute check](../../scheduling.md#failures) |
| ID | `workload-start/START`, with the ID of the instance. At most one is open. The reuse policy is `ALLOW_DUPLICATE_FAILED_ONLY` |
| Task queue | The one of the server's own Temporal worker |
| Input | The ID of the instance (proposed) |
| Result | The end of the instance. It has the outcome and a reference to the output, which says whether it's complete |

It runs on the server, because there's no worker until the [scheduler](../../scheduling.md#a-pass-of-the-scheduler) has chosen one.

These pages have the rest:

- [Activities](activities.md)
- [Faults](faults.md)

## States

![The workload dispatcher starts in placing, and goes to claiming after a reservation. A claim leads on to watching, while a withdrawal goes through withdrawing and back to placing, where the next reservation can come from another worker. Every state leads to finished when the instance ends.](./states.d2)

A state here is a step of the workflow. The [placement state of the instance](../../scheduling.md#the-placement-states-of-an-instance) is in the row, and the server changes it in one transaction each time.

| State | Placement state | When | To | What the workload dispatcher does |
| --- | --- | --- | --- | --- |
| `placing` | `held` or `waiting` | The scheduler reserves a worker | `claiming` | Waits in `AwaitPlacement`, and then starts the runner on that worker's queue |
| `placing` | `withdrawn` | A hold or a withdrawal is faster than the runner's start | `withdrawing` | Gets `withdrawn` from `AwaitPlacement`, and doesn't start a runner |
| `claiming` | `reserved` | The worker claims | `watching` | Waits in `AwaitClaim` |
| `claiming` | `withdrawn` | The server, the worker, or a hold withdraws | `withdrawing` | Makes sure that the runner has ended |
| `claiming` | `ended` | The worker sends a reason that no worker can get past | finished | Returns the end |
| `withdrawing` | `withdrawn` | This number has no runner that's still open, also if none ever started | `placing` | Puts the instance back to `waiting`, or to `held` if there's a hold, until the last release |
| `watching` | `claimed` | The instance ends | finished | Waits in `AwaitEnd` |
| Any | `ended` | Somebody stopped it, or no registered worker fits | finished | Terminates a runner if no worker claimed the instance, and returns the end |

**Until the server has a scheduler, `AwaitPlacement` makes the reservation itself.** That's so in [the split](../../scheduling.md#the-split), the step before placement. The caller names the worker.

**A new workload dispatcher for the same instance reads the row first,** and goes on from the matching state. If the row is `reserved` and a runner with the reservation's number already exists, it waits in `AwaitClaim` (proposed).

**The dispatcher doesn't follow the main process.** The worker's reports say when it runs, the server writes that time into the row, and `WaitRunning` in the calling workflow waits for it.

**After 100 withdrawals,** it starts over with `ContinueAsNew`, at a moment without an open child.

## Open questions

**What ends the open runs of calling workflows at an update?** The server terminates its workload dispatchers. [The design proposes](../../scheduling.md#updates) that the update also ends the open runs of workflows that start workloads, because their histories may not replay. It's not settled how. [Step 5](../../scheduling.md#order-of-work) has to answer this before a workflow starts agents.
