---
type: Architecture
title: Faults of the workload runner
description: The stops, restarts, and updates of the workload runner, with its faults and tests.
x-afakt-id: 01mb12wmraft9vk7hdnhtxk041
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the workload runner

This page says what stops the [workload runner](index.md), what can go wrong in it, and which tests have to pass.

## Stop, cancellation, restarts, and upgrades

| What happens | What the runner does |
| --- | --- |
| A stop before the claim | The server marks the row, the instance ends, and the workload dispatcher terminates the runner. The next answer to a report tells the worker to stop the preparation |
| A stop after the claim | The open report gets its answer at once, because the stop is new to the worker. The program stops the workload, and the runner goes on waiting |
| Somebody cancels the runner | It ignores the cancellation, because only a stop ends a workload (proposed) |
| The server restarts | The runner is on the worker, and goes on. It repeats a claim that the server didn't answer, and the program repeats the end |
| The worker restarts | Before its first report, the program goes through the workload folders and [adopts](../../supervision.md#adoption) running supervisors. Anything slow comes after that report. A new preparation is one example. The [restart table](../../scheduling.md#restart-of-a-worker) has each case. The next try of the runner's activity only waits again |
| An update of the worker | It terminates the open runners, and leaves supervisors and workloads alone (proposed). Before a claim, the server [withdraws the reservation](../../scheduling.md#failures), and the instance gets a worker again. After a claim, the program goes on from its folders |
| The runner fails or somebody terminates it | A claimed workload goes on. The program cleans up and sends the end in the same way |

**The main process starts at most once for each instance.** The supervisor writes a marker before the instance's first command runs. After a restart, a worker that doesn't find a start time ends the instance with the reason `NotStarted`, and the workload may run elsewhere. With a start time and no exit status, it reports `Lost`. It [never starts the main process again](../../scheduling.md#restart-of-a-worker) under this number.

**Only preparations after a claim count toward the limit of three.** A worker that restarts then prepares the workload again, and after the third failure the instance ends as `Failed`. A failed preparation before the claim goes to the server, as under [States](index.md#states).

## Faults

The linked fault pages describe `main`, where one workflow runs a whole launch. Their responses have to move to this workflow. The scores are severity times occurrence, both guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| [The image registry is unreachable](../../../../faults/image-registry-unreachable.md) | The preparation fails | The reason from the worker | The server leaves this worker out | 2 × 2 = 4 |
| [A download is slow or stops](../../../../faults/image-download-slow.md) | The preparation stands still | The progress in the reports | The server withdraws the reservation after two minutes | 1 × 3 = 3 |
| [The disk is full](../../../../faults/mac-disk-full.md) | The preparation fails, or a running workload stops | The disk check | The server leaves this worker out | 2 × 2 = 4 |
| [The guest doesn't boot](../../../../faults/guest-boot-fails.md) | No main process | The boot's time limit | The program reports the instance as `Failed` with that reason (proposed) | 2 × 2 = 4 |
| [The supervisor crashes](../../../../faults/supervisor-crash.md) | The worker loses the workload | A free lock file at adoption | End as `Lost` if there's a start time, and as `NotStarted` without one | 3 × 1 = 3 |
| [The Mac sleeps](../../../../faults/mac-sleeps.md) | Reports stop | The server shows the workload as unreachable | Keep the workload, and don't start a second copy | 2 × 3 = 6, critical |
| [The Mac restarts](../../../../faults/mac-restarts.md) | The virtual machine stops | The restart table | Report what [the table](../../scheduling.md#restart-of-a-worker) says | 3 × 2 = 6, critical |
| The worker reports a workload without a current reservation | It keeps memory and disk | The report | The server tells the worker to stop it, and places nothing there until it's gone. A workload with a confirmed end doesn't count | 2 × 2 = 4 |

## Tests that have to pass

These come from the [tests of the design](../../scheduling.md#tests-that-have-to-pass), and run with files, not in memory.

- A worker stops between the reservation and the claim. The workload runs once on another worker, and the first one boots nothing after its return.
- A restart of the worker at each point between the claim and the end. The main process starts at most once, its outcome arrives, and the room is free.
- A report overtakes the message with the end. The outcome is still the reported one, and never `Lost`.
- A 10-minute download keeps its reservation, but the server withdraws it from one that hangs.
- A stop at each point between the reservation and the end. Nothing of the workload runs afterwards, even if the worker misses an answer.
- A removed worker comes back while its virtual machine runs. It destroys the machine and keeps the disks.
- A lint rule refuses an import of the agents layer in the code of `afakt-worker`.
- Somebody terminates the runner after the claim. The workload goes on, and its end still arrives (proposed).
