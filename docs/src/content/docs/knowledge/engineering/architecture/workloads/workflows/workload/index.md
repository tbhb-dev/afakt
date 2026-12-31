---
type: Architecture
title: Workload workflow
description: The server workflow that follows a workload from creation to deletion.
x-afakt-id: 01mb3j3av8e2eafja1xwv64z0x
x-afakt-architecture-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:26:42Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload workflow

For each workload, the server starts one `Workload` workflow on its own Temporal worker. The workflow lasts from creation through deletion and uses the ID `workload/<id>` with the workload's ID. Callers use the [operations for launchers](../../launchers.md). Their own workflows can end while lifecycle tracking continues.

Lifecycle tracking reads the workload and its current [instance row](../../scheduling.md#the-placement-states-of-an-instance). The scheduler places instances. Workers exchange reports, reservations, and stops with the server. This workflow comes [after worker claims and execution](../../scheduling.md#order-of-work).

## Lifecycle

![The server starts a workflow after it records the workload. While following an instance, the workflow can request a stop at the deadline or request a new instance on restart. A deletion leads to cleanup, then termination.](./states.d2)

| Workflow state | What the rows say | What the workflow does |
| --- | --- | --- |
| Following the instance | An instance waits or has a reservation | Waits for a change |
| Following the instance | A worker claims the instance | Watches its lease and requests a stop at the deadline |
| Following the instance | A restart is due | Requests the next instance once the previous one has ended |
| Waiting for cleanup | Somebody requests deletion | Requests a stop if needed and follows the worker's cleanup |
| Finished | The server has the confirmations required for [termination](../../lifecycle.md#termination) | Finishes the deletion and ends |

The workflow's result is the completed deletion. Callers read an instance's outcome from its row.

- [Activities](activities.md)
- [Faults](faults.md)
