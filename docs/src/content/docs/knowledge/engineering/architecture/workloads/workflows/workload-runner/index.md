---
type: Architecture
title: Workload runner
description: The workflow on a worker that prepares and claims one workload and waits for its end, with its states.
x-afakt-id: 01mb02p8vcetda7qassbbe0z6c
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload runner

The [workload runner](../../../../../terms/workload-runner.md) handles one reservation on the chosen worker. It prepares and claims the workload, and then only waits for the end. It's the only workflow that an [`afakt-worker`](../../../../../terms/afakt-worker.md) serves. The workflow isn't on `main` yet.

| | |
| --- | --- |
| Started by | The [workload dispatcher](../workload-dispatcher/index.md), as a child with the parent close policy `ABANDON` |
| ID | `workload-runner/START/NUMBER`, with the ID of the instance and the number of the reservation. An ID never comes back |
| Task queue | The one of the chosen worker |
| Input | The ID of the instance and the number (proposed). Contents, such as the standard input or a file, come as [references](../../launchers.md#content-stays-out-of-workflows) |
| Result | Nothing that anybody depends on. The worker reports to the server, and the server's row has the outcome (proposed) |

[From the reservation to the start](../../scheduling.md#from-the-reservation-to-the-start) has the whole exchange. This page has the runner's part of it.

These pages have the rest:

- [Activities](activities.md)
- [Faults](faults.md)

## States

![The runner starts in preparing. From there it goes to claiming, once the disk has room and the images are there, or to refusing, when the preparation fails. If the server accepts the claim, the way goes on to waiting. With a refused claim, it goes straight to finished. Waiting ends there once the server has confirmed the end, and so does refusing. A dashed line leads from finished to a box with the faults that can be behind it, such as a full disk.](./states.d2)

A state here is a step of the workflow. The [placement state of the instance](../../scheduling.md#the-placement-states-of-an-instance) is in the database of the server, which is the one program that writes to it.

| State | Placement state | From | When | To | What the runner does |
| --- | --- | --- | --- | --- | --- |
| `preparing` | `reserved` | Start | The disk has room, and the images are there | `claiming` | Checks the disk space, and downloads missing images. The worker's reports have the instance as `preparing`, with the progress |
| `preparing` | `reserved` | Start | The preparation fails | `refusing` | Sends the reason instead of a claim |
| `refusing` | `reserved` | `preparing` | The server has the reason | finished | Removes what the preparation left, as far as no other instance needs it (proposed). [An unreachable image registry](../../../../faults/image-registry-unreachable.md) or [a full disk](../../../../faults/mac-disk-full.md) can end the workflow here |
| `claiming` | `reserved` | `preparing` | Everything is there | `waiting` | Writes the number into the workload's folder, and claims on `link.sock` |
| `claiming` | `reserved` | `preparing` | The server refuses the claim, because the number is old or somebody stopped the instance | finished | Boots nothing |
| `waiting` | `claimed`, then `ended` | `claiming` | The program has the server's answer to the [end of the instance](../../scheduling.md#the-end-of-an-instance) | finished | Waits, while the program does the rest, from the boot to the report of the end. [A guest that doesn't boot](../../../../faults/guest-boot-fails.md), [a full disk](../../../../faults/mac-disk-full.md), [a crash of the supervisor](../../../../faults/supervisor-crash.md), or [a restart of the Mac](../../../../faults/mac-restarts.md) can end the workflow here |

**For a preparation failure, the server makes the decision.** A reason that no worker could get past ends the instance as `Failed`. Any other reason makes the server withdraw the reservation and [leave this worker out](../../scheduling.md#a-worker-that-cant-take-a-workload) for a while.

**A claim that the server refuses is a normal end.** It happens after a withdrawal or a stop. The runner then ends without an outcome, and the program removes what the preparation left (proposed).

**After the claim, the worker's program does everything.** It boots and adopts, sends the output, stops, cleans up, and reports the end, from the folders of its workloads. It's the only sender of the end. The runner only waits until the program has the server's answer, so a failed or missing runner doesn't change the outcome.

**Each entry in a [report](../../scheduling.md#reports) says how far its instance is:** `preparing`, `starting` after the claim, `running` once the main process has started, or `ending`. The server writes the time of `running` into the row.
