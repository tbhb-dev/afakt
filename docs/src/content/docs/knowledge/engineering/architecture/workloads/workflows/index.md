---
type: Index
title: Workflows of workloads
description: The server workflow that follows the workload lifecycle and its relation to scheduling and the earlier factory's workflows.
status: draft
updated: "2026-12-29"
tags: [afakt, workloads, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of workloads

The server's [Workload workflow](workload/index.md) follows one workload from creation to deletion. Placement stays in the database. Workers receive reservations and stops in report answers.

[Workload scheduling](../scheduling.md) describes placement and worker recovery. [What workloads offer to launchers](../launchers.md) describes how callers start, stop, and wait for workloads.

On `main`, the server keeps rows, states, and stored content for instances, and no worker takes a start yet.

## Earlier workflows

An earlier design of this factory had more workflows, and so did the first design of afakt. These operations cover parts of those designs.

| Earlier workflow | Now |
| --- | --- |
| `run` | [Scheduling](../scheduling.md) handles placement, the worker claims and runs the instance, and the Workload workflow follows the lifecycle |
| `host` | The [list of workers](../scheduling.md#workers), with reports and conditions, and the commands to cordon and remove a worker. It isn't a workflow |
| The release of a workload | [`delete`](../lifecycle.md#termination), whose cleanup the [Workload workflow](workload/index.md) follows |
| `ParkWorkload` | It isn't a workflow. The worker [stores the disks](../storage.md#stored-copies) at the end of each instance |
| `WorkspaceBuild` | The [build workflow](../snapshots.md#the-build-workflow) of snapshots |

### Parts that come later

| Part of the earlier workflows | Until then |
| --- | --- |
| A second copy after some time, for a host that has gone | A person decides when to end the first one. For an automatic second copy, the server first needs proof that the first one can't do anything anymore |

### Parts without a counterpart

| Part of the earlier workflows | Why the design leaves it out |
| --- | --- |
| A deadline for the entire wait for a worker | An instance stays on the list, and [the alarm for a stuck queue](../../../../../../../requirements/server/nothing-starts.yaml) reports a worker with room where nothing starts |
| A gate for a needed tool that's missing | A workload's tools come in its images, so a worker doesn't need them |
| Alarms for a host under pressure | [Step 6](../scheduling.md#order-of-work) brings the conditions, and alarms can use them |
| An alarm for a host that's silent for 30 minutes | [The alarm for a worker that can't start agents](../../../../../../../alarms/worker-cannot-start-agents.yaml) covers a worker that's away |
| A canary for new host settings, checks for drift, and an alarm for a drain that stalls | The setup of the workers' computers isn't part of afakt |
