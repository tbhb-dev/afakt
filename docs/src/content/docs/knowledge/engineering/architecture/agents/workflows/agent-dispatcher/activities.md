---
type: Architecture
title: Activities of the agent dispatcher
description: What the agent dispatcher calls, with the limits and retries of each activity.
x-afakt-id: 01mb12wmrefpy9cstbcggerydw
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, agents, workflows, architecture]
sidebar: {label: Activities, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities of the agent dispatcher

This page lists what the [agent dispatcher](index.md) calls.

## Activities

`StartWorkload`, `Release`, `WaitRunning`, and `Wait` are [calls for launchers](../../../workloads/launchers.md#start-a-workload-and-wait-for-it) from the workloads layer. Other names in the table are proposals.

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `CheckLaunch` (proposed) | Looks for a twin and an account at its limit | It only reads |
| `AwaitAccount` (proposed) | Waits for a change of the launch's account: a reset, or a limit while another account is free | It reads the account again |
| `PrepareWorkspace` (proposed) | Gets the workspace for the commit | It finds the one that an earlier try made |
| `WriteBindingNumber` (proposed) | Writes the number before the creation | It finds the number |
| `StartWorkload` | Creates the workload on hold, and starts the workload dispatcher as a child | The launch ID and the number are the key, so it finds the same start. It also returns the IDs if the server has already started the dispatcher |
| `BindLaunch` (proposed) | Writes the workload and the start in one transaction, unless a stop is there | It finds the binding |
| `HoldForSwitch` (proposed) | Sets the hold, and notes the next profile | It finds the note |
| `StopForSwitch` (proposed) | Stops the old start | It's stopped already |
| `Unbind` (proposed) | Removes the old binding and raises the number, in one transaction | It doesn't find a next profile, and leaves the row alone |
| `Release` | Lifts the hold | An old release can't lift a newer hold |
| `WaitRunning` | Waits until the row has the time of `running`, or the start has ended without it | It reads the row again |
| `MarkRunning` (proposed) | Changes the launch to `running`, and sends the event | The guarded update fails |
| `Wait` | Returns the end of the start | It reads the end again |
| `CollectResult` (proposed) | Runs the harness's adapter on the stored output, and checks drafts | The same input gives the same result |
| `StoreResult` (proposed) | Stores the result and ends the access, with the event | The launch has ended already, so nothing changes |

Every number in this table is a proposal.

| Kind of activity | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| Database only | 10 seconds | None | 1 minute in all |
| `PrepareWorkspace` | 30 minutes | Every 10 seconds, timeout 1 minute | 3 |
| `CollectResult` | 10 minutes | Every 10 seconds, timeout 1 minute | 3 |
| `StoreResult` | 30 seconds | None | 1 minute in all, then one try at a time, as for work [that has to finish](../../../fdir/workflows.md#after-the-last-try) |
| `AwaitAccount`, `WaitRunning`, `Wait` | 24 hours, after which the next try goes on | Every 10 seconds, timeout 1 minute | No limit |

**The waits have no limit on their tries or their total time** (proposed), as the [exception for waits](../../../fdir/workflows.md#the-rules-in-a-workflow) allows. The launch's `time_limit` counts only from the claim, as the workload's `active_deadline`.

**After the last try, the dispatcher first stops what it started** (proposed). The one exception is a harness that runs already:

| Activity | After its last try |
| --- | --- |
| `MarkRunning` | The dispatcher goes on to `Wait`. The launch shows as `queued` until it ends |
| Any other that has a start | The dispatcher stops the start with one try at a time, and waits for its end. The launch then ends as `failed` with the fault's name |
| One without a start | The launch ends as `failed` with the fault's name |

Whoever waits for the launch gets an answer in each case.
