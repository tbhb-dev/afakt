---
type: Architecture
title: Workload runner
description: The workflow on a worker that takes one reservation from preparation to cleanup, with its states, activities, what a stop or a restart does, its faults, and its tests.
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

The [workload runner](../../../../terms/workload-runner.md) handles one reservation on the chosen worker, from the preparation of the workload to the cleanup. It's the only workflow that an [`afakt-worker`](../../../../terms/afakt-worker.md) serves. None of this is on `main` yet.

| | |
| --- | --- |
| Started by | The [workload dispatcher](workload-dispatcher.md), as a child with the parent close policy `ABANDON` |
| ID | `workload-runner/START/NUMBER`, with the ID of the start and the number of the reservation. An ID never comes back |
| Task queue | The one of the chosen worker |
| Input | The ID of the start and the number (proposed). Contents, such as an input or a file, come as [references](../launchers.md#content-stays-out-of-workflows) |
| Result | Nothing that anybody depends on. The worker reports to the server, and the server's row has the outcome (proposed) |

[From the reservation to the start](../scheduling.md#from-the-reservation-to-the-start) has the whole exchange. This page has the runner's part of it.

## States

![The runner starts in preparing. From there it goes to claiming, once the disk has room and the images are there, or to refusing, when the preparation fails. A claim that the server accepts leads to running, and a claim that it refuses leads to cleaning. When the workload ends or somebody stops it, running leads to cleaning. From cleaning after a claim, the runner goes to reporting, and it's finished once the server has confirmed the end. Without a claim, cleaning and refusing also lead to finished.](./workload-runner.d2)

A state here is a step of the workflow. The [state of the start](../scheduling.md#the-states-of-a-start) is in the database of the server, which is the one program that writes to it.

| State | State of the start | From | When | To | What the runner does |
| --- | --- | --- | --- | --- | --- |
| `preparing` | `reserved` | Start | The disk has room, and the images are there | `claiming` | Checks the disk space, and downloads missing images. The worker's reports have the start as `preparing`, with the progress |
| `preparing` | `reserved` | Start | The preparation fails | `refusing` | Sends the reason instead of a claim |
| `refusing` | `reserved` | `preparing` | The server has the reason | finished | Removes what the preparation left, as far as no other start needs it (proposed) |
| `claiming` | `reserved` | `preparing` | Everything is there | `running` | Writes the number into the workload's folder, and claims on `link.sock` |
| `claiming` | `reserved` | `preparing` | The server refuses the claim, because the number is old or somebody stopped the start | `cleaning` | Boots nothing |
| `running` | `claimed` | `claiming` | The server accepts the claim | `cleaning` | Creates the virtual machine and follows it until the workload ends. It sends the output to the server while the process runs |
| `cleaning` | `claimed` | `running` | The workload has ended | `reporting` | Destroys the virtual machine, and confirms that it's gone |
| `cleaning` | Not claimed by this runner | `claiming` | The server has refused the claim | finished | Removes what the preparation left (proposed) |
| `reporting` | `claimed`, then `ended` | `cleaning` | The virtual machine no longer exists | finished | Sends the [end of the start](../scheduling.md#the-end-of-a-start), and repeats it until the server answers |

**For a preparation failure, the server makes the decision.** A reason that no worker could get past ends the start as failed. Any other reason makes the server withdraw the reservation and [leave this worker out](../scheduling.md#a-worker-that-cant-take-a-workload) for a while.

**A claim that the server refuses is a normal end.** It happens after a withdrawal or a stop. The runner then ends without a report of the outcome (proposed).

## Activities

The design doesn't give the runner's activities, so these names are proposals.

| Activity (proposed) | What it does | If it runs twice |
| --- | --- | --- |
| `PrepareStart` | Checks the disk, downloads images | Downloads only what's missing |
| `ClaimStart` | Writes the number into the folder, and claims | The server gives the same answer |
| `RunWorkload` | Boots, follows the workload, and sends the output | It first reads the folder, and follows the [restart table](../scheduling.md#restart-of-a-worker) |
| `CleanUpWorkload` | Destroys the virtual machine, and confirms it | It finds nothing to destroy |
| `ReportEnd` | Sends the outcome until the server answers | The server ignores a repeated message |

| Activity (proposed) | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| `PrepareStart` | 24 hours, because a download can be long | Every 10 seconds with the progress, timeout 1 minute | 3 |
| `ClaimStart` | 10 seconds | None | No limit |
| `RunWorkload` | 24 hours, then the next try takes the workload over | Every 10 seconds, timeout 1 minute | No limit |
| `CleanUpWorkload` | 5 minutes | Every 10 seconds, timeout 1 minute | 3, then one try at a time, as for [a cleanup that has to finish](../../fdir/workflows.md#after-the-last-try) |
| `ReportEnd` | 1 minute | None | No limit |

All numbers in this table are proposals. The design's only limit for a preparation is on the server: two minutes without progress make it [withdraw the reservation](../scheduling.md#failures).

**`ClaimStart`, `RunWorkload`, and `ReportEnd` have no limit on their tries** (proposed). That departs from the [rule for workflows](../../fdir/workflows.md#the-rules-in-a-workflow) that each activity limits its tries and its time. A limit would end the watch over a workload that still runs.

**The room comes back only with a confirmed cleanup.** When the worker knows the outcome but can't confirm the end of the virtual machine, it sends the outcome alone, and the start stays `claimed` until the second message.

## Stop, cancellation, restarts, and upgrades

| What happens | What the runner does |
| --- | --- |
| A stop before the claim | The server marks the row, the start ends, and the workload dispatcher terminates the runner. The next answer to a report tells the worker to stop the preparation |
| A stop after the claim | The answer to the worker's report says so. The worker stops the workload, and the runner goes on to `cleaning` |
| Somebody cancels the runner | It ignores the cancellation, because only a stop ends a workload (proposed) |
| The server restarts | The runner is on the worker, and goes on. It repeats a claim or a report without an answer |
| The worker restarts | The worker goes through the workload folders before it reports. The next try of the activity follows the [restart table](../scheduling.md#restart-of-a-worker), and [adopts](../supervision.md#adoption) a supervisor that runs |
| An update of the worker | The update leaves running supervisors and workloads alone. An open runner would replay its history with the new code. So the update terminates open runners first, and the worker reports from its folders (proposed) |
| The runner fails or somebody terminates it | A claimed workload goes on. Its end comes from the worker, not from the workflow |

**The main process starts at most once for each start.** The supervisor writes a marker before the workload becomes `created`. A worker that finds only the number and the marker reports `lost`, and never starts it again under this number.

The design doesn't say which part of the worker sends the end and cleans up when the runner has failed. The proposal is that the worker program does it from the folders, without the workflow.

## Faults

The linked fault pages describe `main`, where one workflow runs a whole launch. Their responses have to move to this workflow. The scores are severity times occurrence, both guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| [The image registry is unreachable](../../../faults/image-registry-unreachable.md) | The preparation fails | The reason from the worker | The server leaves this worker out | 2 × 2 = 4 |
| [A download is slow or stops](../../../faults/image-download-slow.md) | The preparation stands still | The progress in the reports | The server withdraws the reservation after two minutes | 1 × 3 = 3 |
| [The disk is full](../../../faults/mac-disk-full.md) | The preparation fails, or a running workload stops | The disk check | The server leaves this worker out | 2 × 2 = 4 |
| [The guest doesn't boot](../../../faults/guest-boot-fails.md) | No main process | The boot's time limit | End the start as failed with that reason (proposed) | 2 × 2 = 4 |
| [The supervisor crashes](../../../faults/supervisor-crash.md) | The worker loses the workload | A free lock file at adoption | End as `lost` if the marker is there | 3 × 1 = 3 |
| [The Mac sleeps](../../../faults/mac-sleeps.md) | Reports stop | The server shows the workload as unreachable | Keep the workload, and don't start a second copy | 2 × 3 = 6, critical |
| [The Mac restarts](../../../faults/mac-restarts.md) | The virtual machine stops | The restart table | Report `lost` | 3 × 2 = 6, critical |
| The worker reports a workload without a current reservation | It keeps memory and disk | The report | The server tells the worker to stop it, and places nothing there | 2 × 2 = 4 |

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

## Open questions

1. **What happens to open runners at an update?** The design says that runners aren't affected by a new version of the server. A new version of the worker changes their code, and afakt doesn't have [version checks](../../../../../../../rules/engineering/changes.yaml). The proposal is in the table above.
2. **Who cleans up without a runner?** See [the table of events](#stop-cancellation-restarts-and-upgrades).
3. **What does “fails three times” count?** The design says that a start ends as failed after three failed preparations, in the text on restarts. It also says that a reason from this worker only makes the server leave it out. The proposal is that the three count only the tries on one worker after its restarts.
