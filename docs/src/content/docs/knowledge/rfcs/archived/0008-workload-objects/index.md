---
type: RFC
title: Objects for workloads, tasks, and conversations
description: Proposed a lasting workload with one instance for each boot, separate types for agent tasks and conversations, and which files survive between boots.
x-afakt-id: 01mb1aatpffa5bshxtwh1az062
x-afakt-label: RFC-0008
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [workloads, agents, workspaces]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Objects for workloads, tasks, and conversations

The operator approved this proposal. The design is now in the architecture, and only those pages get updates:

| Part of the proposal | Page |
| --- | --- |
| The types, what survives between boots, idle conversations, phases, counters, and the effect of a change | [Workloads and instances](../../../engineering/architecture/workloads/instances.md) |
| Tasks, conversations, the agent behind them, routes, and `continuationPolicy` | [Tasks and conversations](../../../engineering/architecture/agents/tasks-and-conversations.md) |
| The disks, stored copies, and deletion by age | [Storage](../../../engineering/architecture/workloads/storage.md) |
| The volume for the project's files | [The workspace volume](../../../engineering/architecture/workspaces/volume.md) |
| Copies of a workload's disks, and how the next step of a workflow starts from one | [Snapshots](../../../engineering/architecture/workloads/snapshots.md) |
| Parameters, results, and files of a workload | [Input and output](../../../engineering/architecture/workloads/input-output.md) |
| Files that a boot takes fresh, saved memory, and added rights | [Kept files and saved memory](../../../engineering/architecture/workloads/kept-files.md) |
| What nobody knows yet | [Trials for workloads and instances](../../../engineering/architecture/workloads/instance-trials.md) |

The [schemas](schemas.md) and their examples stay here until the API has these types. [Dropped and replaced](replaced.md) lists what the proposal removed from the design before it.

## Answers of the operator

The operator approved the proposal with four answers:

1. **The [times for deletion](../../../engineering/architecture/workloads/storage.md#deletion-by-age) hold to start with.** A finished workload keeps its files for 7 days, and an idle conversation for 30. Each one is a setting, so real use can correct it.
2. **After afakt has deleted a conversation's files by age, it refuses new messages and says why.** People can still read the transcript, and start a new conversation.
3. **A conversation moves if its worker has no free slot.** The worker gives up the memory and stores the disks, and any worker can go on. Waiting could take hours.
4. **Reviewers start from a [snapshot](../../../engineering/architecture/workloads/snapshots.md).** Each one gets a copy of `/workspace`, so more than one can work at once. A finished task doesn't leave its workspace to anybody.
