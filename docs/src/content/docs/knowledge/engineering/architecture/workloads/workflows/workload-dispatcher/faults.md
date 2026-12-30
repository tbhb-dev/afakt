---
type: Architecture
title: Faults of the workload dispatcher
description: The stops, restarts, and upgrades of the workload dispatcher, with its faults and tests.
x-afakt-id: 01mb12wmr2e1ntrz6990w7v28q
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the workload dispatcher

This page says what stops the [workload dispatcher](index.md), what can go wrong in it, and which tests have to pass.

## Stop, cancellation, restarts, and upgrades

| What happens | What the workload dispatcher does |
| --- | --- |
| A stop of the instance | The stop is a mark in the row. An instance that isn't claimed ends at once. A claimed one ends when the worker reports it |
| Somebody cancels a calling workflow | Its [call](../../launchers.md#start-a-workload-and-wait-for-it) marks the instance as stopped and waits for the end. It starts the child in a context that the cancellation doesn't affect |
| Somebody cancels or terminates it | The workload goes on. Within a minute, the server starts a successor |
| The server restarts | The row and the history are still there. The activities read the row again |
| A worker restarts | The workload dispatcher goes on waiting. The server withdraws an instance's reservation that doesn't get a claim, as under [Failures](../../scheduling.md#failures) |
| A new version of the server | It terminates the open workload dispatchers and starts new ones, which go on from the row |

For the last row, afakt doesn't need version checks, because the workload dispatcher doesn't keep state of its own.

**A caller depends on the row, and not on its child.** If the server's check has already started the dispatcher, `StartWorkload` still returns the same IDs. A hold stays, and the caller goes on to `Release`. Only `Wait` waits for the end. It uses `AwaitEnd` if the child belongs to somebody else, or has failed and got a successor.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The server ends between writing the row and starting the workflow | The instance waits without a workflow | The every-minute check | Start one, which goes on from the row | 1 × 3 = 3 |
| The workflow fails | The instance stands still | The same check, and the [stuck workflows](../../../fdir/workflows.md#stuck-workflows) detector | A successor | 2 × 2 = 4 |
| [A worker stops reporting](../../../../faults/remote-worker-unavailable.md) before the claim | The instance waits in `reserved` | No report for 30 seconds | Withdraw, and wait again | 1 × 3 = 3 |
| The runner never starts on the worker | No preparation | The instance isn't in the reports after two minutes | Withdraw, and mark the worker `NotPolling` | 2 × 2 = 4 |
| A worker stops reporting after the claim | The instance keeps its room | The workload shows as unreachable after a minute | Wait. Only a person can end it | 2 × 3 = 6, critical |
| The server leaves out each worker with room | The instance waits | After three minutes, the alarm for a stuck queue | A person removes the cause | 2 × 2 = 4 |

The linked fault page still describes `main`, where a person chooses the worker for each launch.

## Tests that have to pass

- The placement states of an instance, with random orders, repetitions, and losses of every message. No order starts a main process twice or loses a reported outcome.
- Somebody terminates a workload dispatcher, and the caller still gets the result of the same instance.
- The server's check starts a dispatcher before the caller does. The caller still gets the IDs, the hold stays, and `Release` works.
- A hold arrives before the runner starts. The instance goes back to `held`, also without any runner.
- A restart of the server while workloads wait. They start in the same order as without it.
- A stop at each point between the reservation and the end. Nothing of the workload runs afterwards.
- A worker loses only its connection to Temporal. The instance moves to another worker after one missed claim.
- After more than 100 withdrawals, the workflow goes on in a new run. It keeps any stop, and doesn't start a second runner (proposed).
- A workload dispatcher that finds a runner with the reservation's ID waits for the claim, and doesn't start another (proposed).
- A lint rule refuses an import of the agents layer in this code.

[Workload scheduling](../../scheduling.md#tests-that-have-to-pass) has the tests of the scheduler.
