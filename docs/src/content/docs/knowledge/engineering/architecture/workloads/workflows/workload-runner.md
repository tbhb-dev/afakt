---
type: Architecture
title: Workload runner
description: The workflow on a worker that prepares and claims one reservation and then waits for its end, with its states, activities, what a stop or a restart does, its faults, and its tests.
x-afakt-id: 01mb02p8vcetda7qassbbe0z6c
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Workload runner, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload runner

The [workload runner](../../../../terms/workload-runner.md) handles one reservation on the chosen worker. It prepares and claims the workload, and then only waits for the end. It's the only workflow that an [`afakt-worker`](../../../../terms/afakt-worker.md) serves. None of this is on `main` yet.

| | |
| --- | --- |
| Started by | The [workload dispatcher](workload-dispatcher.md), as a child with the parent close policy `ABANDON` |
| ID | `workload-runner/START/NUMBER`, with the ID of the start and the number of the reservation. An ID never comes back |
| Task queue | The one of the chosen worker |
| Input | The ID of the start and the number (proposed). Contents, such as an input or a file, come as [references](../launchers.md#content-stays-out-of-workflows) |
| Result | Nothing that anybody depends on. The worker reports to the server, and the server's row has the outcome (proposed) |

[From the reservation to the start](../scheduling.md#from-the-reservation-to-the-start) has the whole exchange. This page has the runner's part of it.

## States

![The runner starts in preparing. From there it goes to claiming, once the disk has room and the images are there, or to refusing, when the preparation fails. If the server accepts the claim, the way goes on to waiting. With a refused claim, it goes straight to finished. Waiting ends there once the server has confirmed the end, and so does refusing.](./workload-runner.d2)

A state here is a step of the workflow. The [state of the start](../scheduling.md#the-states-of-a-start) is in the database of the server, which is the one program that writes to it.

| State | State of the start | From | When | To | What the runner does |
| --- | --- | --- | --- | --- | --- |
| `preparing` | `reserved` | Start | The disk has room, and the images are there | `claiming` | Checks the disk space, and downloads missing images. The worker's reports have the start as `preparing`, with the progress |
| `preparing` | `reserved` | Start | The preparation fails | `refusing` | Sends the reason instead of a claim |
| `refusing` | `reserved` | `preparing` | The server has the reason | finished | Removes what the preparation left, as far as no other start needs it (proposed) |
| `claiming` | `reserved` | `preparing` | Everything is there | `waiting` | Writes the number into the workload's folder, and claims on `link.sock` |
| `claiming` | `reserved` | `preparing` | The server refuses the claim, because the number is old or somebody stopped the start | finished | Boots nothing |
| `waiting` | `claimed`, then `ended` | `claiming` | The program has the server's answer to the [end of the start](../scheduling.md#the-end-of-a-start) | finished | Waits, while the program does the rest, from the boot to the report of the end |

**For a preparation failure, the server makes the decision.** A reason that no worker could get past ends the start as failed. Any other reason makes the server withdraw the reservation and [leave this worker out](../scheduling.md#a-worker-that-cant-take-a-workload) for a while.

**A claim that the server refuses is a normal end.** It happens after a withdrawal or a stop. The runner then ends without an outcome, and the program removes what the preparation left (proposed).

**After the claim, the worker's program does everything.** It boots and adopts, sends the output, stops, cleans up, and reports the end, from the folders of its workloads. It's the only sender of the end. The runner only waits until the program has the server's answer, so a failed or missing runner doesn't change the outcome.

**Each entry in a [report](../scheduling.md#reports) says how far its start is:** `preparing`, `starting` after the claim, `running` once the main process has started, or `ending`. The server writes the time of `running` into the row.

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
| `ClaimStart`, `SendRefusal` | 10 seconds | None | 1 minute in all, then [one try at a time](../../fdir/workflows.md#after-the-last-try) |
| `AwaitReported` | 24 hours, then the next try goes on | Every 10 seconds, timeout 1 minute | No limit |

All numbers in this table are proposals. The design's only limit for a preparation is on the server: two minutes without progress make it [withdraw the reservation](../scheduling.md#failures).

**Only `AwaitReported` has no limit on its tries** (proposed), as the [exception for waits](../../fdir/workflows.md#the-rules-in-a-workflow) allows. A limit would end the watch over a workload that still runs.

**A claim without an answer for a minute becomes a fault.** The runner reports it as `unresolved`, and then tries once every 30 seconds (proposed). It ends with the server's answer. If the server has withdrawn the reservation meanwhile, that answer is a refusal, and nothing boots.

**The room comes back only with a confirmed cleanup.** When the program knows the outcome but can't confirm the end of the virtual machine, it sends the outcome alone, and the start stays `claimed` until the second message. It goes on trying at a slow, fixed interval, and reports the fault as `unresolved`, as for [work that has to finish](../../fdir/workflows.md#after-the-last-try) (proposed).

## Stop, cancellation, restarts, and upgrades

| What happens | What the runner does |
| --- | --- |
| A stop before the claim | The server marks the row, the start ends, and the workload dispatcher terminates the runner. The next answer to a report tells the worker to stop the preparation |
| A stop after the claim | The open report gets its answer at once, because the stop is new to the worker. The program stops the workload, and the runner goes on waiting |
| Somebody cancels the runner | It ignores the cancellation, because only a stop ends a workload (proposed) |
| The server restarts | The runner is on the worker, and goes on. It repeats a claim that the server didn't answer, and the program repeats the end |
| The worker restarts | Before its first report, the program goes through the workload folders and [adopts](../supervision.md#adoption) running supervisors. Anything slow comes after that report. A new preparation is one example. The [restart table](../scheduling.md#restart-of-a-worker) has each case. The next try of the runner's activity only waits again |
| An update of the worker | It terminates the open runners, and leaves supervisors and workloads alone (proposed). Before a claim, the server [withdraws the reservation](../scheduling.md#failures), and the start gets a worker again. After a claim, the program goes on from its folders |
| The runner fails or somebody terminates it | A claimed workload goes on. The program cleans up and sends the end in the same way |

**The main process starts at most once for each start.** The supervisor writes a marker before the workload becomes `created`. A worker that finds only the number and the marker reports `lost`, and never starts it again under this number.

**Only preparations after a claim count toward the limit of three.** A worker that restarts then prepares the workload again, and after the third failure the start ends as failed. A failed preparation before the claim goes to the server, as under [States](#states).

## Faults

The linked fault pages describe `main`, where one workflow runs a whole launch. Their responses have to move to this workflow. The scores are severity times occurrence, both guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| [The image registry is unreachable](../../../faults/image-registry-unreachable.md) | The preparation fails | The reason from the worker | The server leaves this worker out | 2 × 2 = 4 |
| [A download is slow or stops](../../../faults/image-download-slow.md) | The preparation stands still | The progress in the reports | The server withdraws the reservation after two minutes | 1 × 3 = 3 |
| [The disk is full](../../../faults/mac-disk-full.md) | The preparation fails, or a running workload stops | The disk check | The server leaves this worker out | 2 × 2 = 4 |
| [The guest doesn't boot](../../../faults/guest-boot-fails.md) | No main process | The boot's time limit | The program reports the start as failed with that reason (proposed) | 2 × 2 = 4 |
| [The supervisor crashes](../../../faults/supervisor-crash.md) | The worker loses the workload | A free lock file at adoption | End as `lost` if the marker is there | 3 × 1 = 3 |
| [The Mac sleeps](../../../faults/mac-sleeps.md) | Reports stop | The server shows the workload as unreachable | Keep the workload, and don't start a second copy | 2 × 3 = 6, critical |
| [The Mac restarts](../../../faults/mac-restarts.md) | The virtual machine stops | The restart table | Report `lost` | 3 × 2 = 6, critical |
| The worker reports a workload without a current reservation | It keeps memory and disk | The report | The server tells the worker to stop it, and places nothing there until it's gone. A workload with a confirmed end doesn't count | 2 × 2 = 4 |

## Tests that have to pass

These come from the [tests of the design](../scheduling.md#tests-that-have-to-pass), and run with files, not in memory.

- A worker stops between the reservation and the claim. The workload runs once on another worker, and the first one boots nothing after its return.
- A restart of the worker at each point between the claim and the end. The main process starts at most once, its outcome arrives, and the room is free.
- A report overtakes the message with the end. The outcome is still the reported one, and never `lost`.
- A 10-minute download keeps its reservation, but the server withdraws it from one that hangs.
- A stop at each point between the reservation and the end. Nothing of the workload runs afterwards, even if the worker misses an answer.
- A removed worker comes back while its virtual machine runs. It destroys the machine and keeps the disks.
- A lint rule refuses an import of the agents layer in the code of `afakt-worker`.
- Somebody terminates the runner after the claim. The workload goes on, and its end still arrives (proposed).
