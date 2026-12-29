---
type: Architecture
title: Workload dispatcher
description: The workflow in the server that follows one start of a workload from the waiting list to its end, with its states, activities, what a stop or a restart does, its faults, and its tests.
x-afakt-id: 01mb02p8vqe3va3hkbgm4zdxet
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Workload dispatcher, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload dispatcher

The [workload dispatcher](../../../../terms/workload-dispatcher.md) follows one start of a workload. First it waits for a worker. There it starts the [workload runner](workload-runner.md), and at the end it returns the outcome. It keeps nothing that isn't in the start's row. None of this is on `main` yet.

| | |
| --- | --- |
| Started by | A calling workflow as a child, the API server, or the server's [every-minute check](../scheduling.md#failures) |
| ID | `workload-start/START`, with the ID of the start. At most one is open. The reuse policy is `ALLOW_DUPLICATE_FAILED_ONLY` |
| Task queue | The one of the server's own Temporal worker |
| Input | The ID of the start (proposed) |
| Result | The end of the start. It has the outcome and a reference to the output, which says whether it's complete |

It runs on the server, because there's no worker until the [scheduler](../scheduling.md#a-pass-of-the-scheduler) has chosen one.

## States

![The workload dispatcher starts in placing, and goes to claiming after a reservation. A claim leads on to watching, while a withdrawal goes through withdrawing and back to placing, where the next reservation can come from another worker. Placing, claiming, and watching lead to finished when the start ends.](./workload-dispatcher.d2)

A state here is a step of the workflow. The [state of the start](../scheduling.md#the-states-of-a-start) is in the row, and the server changes it in one transaction each time.

| State | State of the start | When | To | What the workload dispatcher does |
| --- | --- | --- | --- | --- |
| `placing` | `held` or `waiting` | The scheduler reserves a worker | `claiming` | Waits in `AwaitPlacement`, and then starts the runner on that worker's queue |
| `placing` | `withdrawn` | A hold or a withdrawal is faster than the runner's start | `withdrawing` | Gets `withdrawn` from `AwaitPlacement`, and doesn't start a runner |
| `claiming` | `reserved` | The worker claims | `watching` | Waits in `AwaitClaim` |
| `claiming` | `withdrawn` | The server, the worker, or a hold withdraws | `withdrawing` | Makes sure that the runner has ended |
| `claiming` | `ended` | The worker sends a reason that no worker can get past | finished | Returns the end |
| `withdrawing` | `withdrawn` | This number has no runner that's still open, also if none ever started | `placing` | Puts the start back to `waiting`, or to `held` if there's a hold, until the last release |
| `watching` | `claimed` | The start ends | finished | Waits in `AwaitEnd` |
| Any | `ended` | Somebody stopped it, or no registered worker fits | finished | Terminates a runner if no worker claimed the start, and returns the end |

**Until the server has a scheduler, `AwaitPlacement` makes the reservation itself.** That's so in [the split](../scheduling.md#the-split), the step before placement. The caller names the worker.

**A new workload dispatcher for the same start reads the row first,** and goes on from the matching state. If the row is `reserved` and a runner with the reservation's number already exists, it waits in `AwaitClaim` (proposed).

**The dispatcher doesn't follow the main process.** The worker's reports say when it runs, the server writes that time into the row, and `WaitRunning` in the calling workflow waits for it.

**After 100 withdrawals,** it starts over with `ContinueAsNew`, at a moment without an open child.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `AwaitPlacement` | Waits for a reservation, and returns the worker and the number. It can also return `withdrawn` or `ended` | It reads the row again |
| `AwaitClaim` | Waits for `claimed`, `withdrawn`, or `ended` | The same |
| `AwaitEnd` | Waits for the end of the start | Also reads the row again |
| `StopRunner` (proposed) | Makes sure that no runner for the number is open. It terminates one through the Temporal client, without the worker's help | A runner that never started or has ended is fine |
| `ReturnToList` (proposed) | Changes `withdrawn` to `waiting` or `held`, unless somebody stopped the start | The change no longer applies |

According to the design, the waiting activities send heartbeats. It doesn't give times. Every number below is a proposal.

| Activity | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| `AwaitPlacement`, `AwaitClaim`, `AwaitEnd` | 24 hours, after which the next try goes on | Every 10 seconds, timeout 1 minute | No limit |
| `StopRunner`, `ReturnToList` | 10 seconds | None | 1 minute in all, then [one try at a time](../../fdir/workflows.md#after-the-last-try) |

**A wait has no limit on its tries or its total time,** as the [exception for waits](../../fdir/workflows.md#the-rules-in-a-workflow) allows (proposed). A start can wait for days for a free worker. The server's [alarm for a stuck queue](../scheduling.md#failures) and the deadline of the workload are the limits.

Neither heartbeats nor these retries add to the history, so a day of waiting leaves only the start and the end of an activity there.

## Stop, cancellation, restarts, and upgrades

| What happens | What the workload dispatcher does |
| --- | --- |
| A stop of the start | The stop is a mark in the row. A start that isn't claimed ends at once. A claimed one ends when the worker reports it |
| Somebody cancels a calling workflow | Its [call](../launchers.md#start-a-workload-and-wait-for-it) marks the start as stopped and waits for the end. It starts the child in a context that the cancellation doesn't affect |
| Somebody cancels or terminates it | The workload goes on. Within a minute, the server starts a successor |
| The server restarts | The row and the history are still there. The activities read the row again |
| A worker restarts | The workload dispatcher goes on waiting. The server withdraws a start that doesn't get a claim, as under [Failures](../scheduling.md#failures) |
| A new version of the server | It terminates the open workload dispatchers and starts new ones, which go on from the row |

For the last row, afakt doesn't need version checks, because the workload dispatcher doesn't keep state of its own.

**A caller depends on the row, and not on its child.** If the server's check has already started the dispatcher, `StartWorkload` still returns the same IDs. A hold stays, and the caller goes on to `Release`. Only `Wait` waits for the end. It uses `AwaitEnd` if the child belongs to somebody else, or has failed and got a successor.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The server ends between writing the row and starting the workflow | The start waits without a workflow | The every-minute check | Start one, which goes on from the row | 1 × 3 = 3 |
| The workflow fails | The start stands still | The same check, and the [stuck workflows](../../fdir/workflows.md#stuck-workflows) detector | A successor | 2 × 2 = 4 |
| [A worker stops reporting](../../../faults/remote-worker-unavailable.md) before the claim | The start waits in `reserved` | No report for 30 seconds | Withdraw, and wait again | 1 × 3 = 3 |
| The runner never starts on the worker | No preparation | The start isn't in the reports after two minutes | Withdraw, and mark the worker `NotPolling` | 2 × 2 = 4 |
| A worker stops reporting after the claim | The start keeps its room | The workload shows as unreachable after a minute | Wait. Only a person can end it | 2 × 3 = 6, critical |
| The server leaves out each worker with room | The start waits | After three minutes, the alarm for a stuck queue | A person removes the cause | 2 × 2 = 4 |

The linked fault page still describes `main`, where a person chooses the worker for each launch.

## Tests that have to pass

- The states of a start, with random orders, repetitions, and losses of every message. No order starts a main process twice or loses a reported outcome.
- Somebody terminates a workload dispatcher, and the caller still gets the result of the same start.
- The server's check starts a dispatcher before the caller does. The caller still gets the IDs, the hold stays, and `Release` works.
- A hold arrives before the runner starts. The start goes back to `held`, also without any runner.
- A restart of the server while workloads wait. They start in the same order as without it.
- A stop at each point between the reservation and the end. Nothing of the workload runs afterwards.
- A worker loses only its connection to Temporal. The start moves to another worker after one missed claim.
- After more than 100 withdrawals, the workflow goes on in a new run. It keeps any stop, and doesn't start a second runner (proposed).
- A workload dispatcher that finds a runner with the reservation's ID waits for the claim, and doesn't start another (proposed).
- A lint rule refuses an import of the agents layer in this code.

[Workload scheduling](../scheduling.md#tests-that-have-to-pass) has the tests of the scheduler.

## Open questions

**What ends the open runs of calling workflows at an update?** The server terminates its workload dispatchers. [The design proposes](../scheduling.md#updates) that the update also ends the open runs of workflows that start workloads, because their histories may not replay. It's not settled how. [Step 5](../scheduling.md#order-of-work) has to answer this before a workflow starts agents.
