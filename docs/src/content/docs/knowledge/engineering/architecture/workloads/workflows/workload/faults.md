---
type: Architecture
title: Faults of the Workload workflow
description: How lifecycle tracking recovers from an interrupted workflow or an unavailable service.
x-afakt-id: 01mb3j7r65e76rbsx4dvpzgjc9
x-afakt-architecture-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:29:07Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the Workload workflow

The [Workload workflow](index.md) can stop while the workload runs. The worker continues to report to the server and the supervisor enforces the deadline. [Placement failures](../../scheduling.md#failures) covers a worker that stops reporting.

## Recovery

At startup and once a minute, the server checks for workloads that still need tracking and starts missing Workload workflows. Each attempt for a workload uses the same workflow ID. A replacement reads the current rows before it acts. On update, the server [replaces the open Workload workflows](../../scheduling.md#updates).

| Fault | Effect | Recovery |
| --- | --- | --- |
| The server stops after it records the workload | The row exists before its lifecycle workflow | The server starts the missing workflow from the row |
| Temporal is unavailable | Lifecycle tracking waits. Placement, claims, running workloads, and recording outcomes continue | Pending restarts and deletions resume from the rows when Temporal returns |
| The workflow stops during a restart or deletion | The last step may already have taken effect | The new workflow reads the same rows. It can create at most one next instance. Deletion waits for the required confirmations |

## Tests that have to pass

- Stop the server after it commits a creation and before it starts the workflow. After restart it starts one workflow for that workload.
- Stop Temporal before a claim or while an instance runs. The worker can still boot the workload and report its outcome. The supervisor enforces the deadline.
- Interrupt the workflow during a restart or deletion. The new workflow creates at most one next instance and finishes a pending deletion after the required confirmations.
