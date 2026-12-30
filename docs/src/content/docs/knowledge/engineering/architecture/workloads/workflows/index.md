---
type: Index
title: Workflows of workloads
description: Temporal workflows that place and run workloads. Covers who starts each one, their shared rules, and what became of the earlier factory's workflows for runs and hosts.
status: draft
updated: "2026-12-29"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of workloads

To place and run a workload, afakt uses Temporal. A workflow waits in the server, and another works on the chosen worker. Everything here is a proposal, and neither workflow has code yet. On `main`, the server already keeps rows, states, and stored content for instances, and a worker takes a start that has a reservation, but no route creates one yet.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Workload dispatcher](workload-dispatcher/index.md) | One instance of a workload | The instance has ended |
| [Workload runner](workload-runner/index.md) | One reservation on one worker | The server has the end, or the reason why there was no claim |

[Workload scheduling](../scheduling.md) says how the server chooses a worker, and [what workloads offer to launchers](../launchers.md) has the calls for a calling workflow.

## Who starts what

| Start | Only starter | When |
| --- | --- | --- |
| Workload dispatcher | A calling workflow, the API server, or the server's check. At most one is open for each instance | An instance begins, or has no open workflow |
| Workload runner | The workload dispatcher | The scheduler has reserved a worker |

## How they work

- **The row decides.** The placement state of an instance is in the server's database. A workflow's memory never replaces a read of it.
- **Content stays out.** Workflows pass on references with ID, size, and digest, never the contents.
- **The programs stay apart.** The server's own Temporal worker runs the workload dispatcher. An `afakt-worker` serves only the workload runner.
- **Neither knows what a workload is for.** They work the same way for every caller.

## Pauses, stops, and cancellation

A stop is a mark in the instance's row, and it never goes away. A cancellation of a calling workflow sets that mark. Cancelling a workflow of this folder doesn't stop a workload. Each page has a table with restarts and updates.

With a [hold](../launchers.md#a-hold), the scheduler skips an instance. It can have more than one hold, and goes on only after the last release.

## Time limits

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that uses only the server's database | 10 seconds | 1 minute |
| A wait for the row | 24 hours, with a heartbeat | None |
| An instance's run | The workload's `activeDeadline`, which the supervisor enforces | None |

The numbers are proposals. [Faults in workflows](../../fdir/workflows.md) has the rules that they come from. They include an exception for waits, and each page lists the activities that use it.

## Common faults

Each page lists its own faults. Both workflows depend on the server, its database, and Temporal. Those have their own pages, such as [the database doesn't answer](../../../faults/database-silent.md) and [the server crashes](../../../faults/server-crash.md).

## Earlier workflows

An earlier design of this factory had more workflows, and so did the first design of afakt. These two cover parts of them.

| Earlier workflow | Now |
| --- | --- |
| `run` | Placement and claims are the workload dispatcher and [scheduling](../scheduling.md). The run on the worker is the workload runner. The other steps of a run aren't part of this layer |
| `host` | The [list of workers](../scheduling.md#workers), with reports and conditions, and the commands to cordon and remove a worker. It isn't a workflow |
| The release of a workload | [`delete`](../lifecycle.md#termination), which goes through a workflow for the workload. Its page is still missing |
| `ParkWorkload` | It isn't a workflow. The worker [stores the disks](../storage.md#stored-copies) at the end of each instance |
| `WorkspaceBuild` | The [build workflow](../snapshots.md#the-build-workflow) of snapshots |

### Parts that come later

| Part of the earlier workflows | Until then |
| --- | --- |
| A second copy after some time, for a host that has gone | A person decides when to end the first one. For an automatic second copy, the server first needs proof that the first one can't do anything anymore |

### Parts without a counterpart

| Part of the earlier workflows | Why the design leaves it out |
| --- | --- |
| A deadline for a worker to claim a run | An instance stays on the list, and [the alarm for a stuck queue](../../../../../../../requirements/server/nothing-starts.yaml) reports a worker with room where nothing starts |
| A gate for a needed tool that's missing | A workload's tools come in its images, so a worker doesn't need them |
| Alarms for a host under pressure | [Step 6](../scheduling.md#order-of-work) brings the conditions, and alarms can use them |
| An alarm for a host that's silent for 30 minutes | [The alarm for a worker that can't start agents](../../../../../../../alarms/worker-cannot-start-agents.yaml) covers a worker that's away |
| A canary for new host settings, checks for drift, and an alarm for a drain that stalls | The setup of the workers' computers isn't part of afakt |
